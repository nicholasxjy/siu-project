package core

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ResourceConflict identifies an unmanaged destination, never a client-supplied path.
type ResourceConflict struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Agent  string `json:"agent"`
	Digest string `json:"digest"`
}

type ConflictResolution struct {
	ResourceConflict
	Action string `json:"action"`
}

func conflictAt(store *Store, kind, name, id string) (*ResourceConflict, error) {
	a := store.Agent(id)
	if a == nil {
		return nil, nil
	}
	var path string
	var value any
	switch kind {
	case "mcp":
		if a.MCP == nil || store.Lib.Applied[id].MCP.Has(name) {
			return nil, nil
		}
		entries, err := readRawMCP(a.MCP)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.name == name {
				path, value = a.MCP.Path, e.value
				break
			}
		}
		if path == "" {
			return nil, nil
		}
	case "skills":
		if a.Skills == "" || ValidName(name) != nil {
			return nil, nil
		}
		path = filepath.Join(a.Skills, name)
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		if samePath(a.Skills, store.SkillsDir()) || LinksTo(path, store.SkillDir(name)) || (store.Lib.Applied[id].Skills.Has(name) && isLink(path)) {
			return nil, nil
		}
		// An unrelated file or directory is never eligible for removal.
		if !isFile(filepath.Join(path, "SKILL.md")) {
			return nil, nil
		}
		hash, err := hashSkillPayload(path, nil)
		if err != nil {
			return nil, err
		}
		link, _ := os.Readlink(path)
		value = []string{hash, link}
	default:
		return nil, fmt.Errorf("unknown kind %q", kind)
	}
	raw, err := json.Marshal([]any{kind, name, id, path, value})
	if err != nil {
		return nil, err
	}
	return &ResourceConflict{Kind: kind, Name: name, Agent: id, Digest: fmt.Sprintf("%x", sha256.Sum256(raw))}, nil
}

func resourceConflicts(store *Store, servers []McpEntry, skills []SkillEntry) ([]ResourceConflict, error) {
	var out []ResourceConflict
	collect := func(kind, name string, agents StringSet) error {
		for _, id := range agents.Sorted() {
			c, err := conflictAt(store, kind, name, id)
			if err != nil {
				return err
			}
			if c != nil {
				out = append(out, *c)
			}
		}
		return nil
	}
	for _, e := range servers {
		if err := collect("mcp", e.Server.Name, e.Agents); err != nil {
			return nil, err
		}
	}
	for _, e := range skills {
		if err := collect("skills", e.Name, e.Agents); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func validateResolutions(conflicts []ResourceConflict, resolutions []ConflictResolution) error {
	pending := make(map[ResourceConflict]bool, len(conflicts))
	for _, c := range conflicts {
		pending[c] = true
	}
	for _, r := range resolutions {
		if !pending[r.ResourceConflict] {
			return errors.New("冲突项已变化或重复，请重新读取后再确认")
		}
		switch r.Action {
		case "keep", "replace", "delete":
		default:
			return errors.New("请选择有效的冲突处理方式")
		}
		delete(pending, r.ResourceConflict)
	}
	if len(pending) != 0 {
		return errors.New("还有未处理的同名冲突，请重新读取并确认每一项")
	}
	return nil
}

// Keeping or deleting a local copy must not install the incoming copy on this Agent.
func applyConflictChoices(servers []McpEntry, skills []SkillEntry, resolutions []ConflictResolution) {
	for _, r := range resolutions {
		if r.Action == "replace" {
			continue
		}
		if r.Kind == "mcp" {
			for _, e := range servers {
				if e.Server.Name == r.Name {
					e.Agents.Delete(r.Agent)
				}
			}
		} else {
			for _, e := range skills {
				if e.Name == r.Name {
					e.Agents.Delete(r.Agent)
				}
			}
		}
	}
}

func resolveLocalConflicts(store *Store, resolutions []ConflictResolution, report *Report) {
	for _, r := range resolutions {
		if r.Action == "keep" {
			continue
		}
		if err := resolveLocalConflict(store, r); err != nil {
			report.Issues = append(report.Issues, fmt.Sprintf("%s · %s：%v", r.Agent, r.Name, err))
		} else {
			report.Changed++
		}
	}
}

// Run after persisting desired state, before sync. Keep a fresh private backup
// for every destructive choice, including when a previous backup already exists.
func resolveLocalConflict(store *Store, r ConflictResolution) error {
	current, err := conflictAt(store, r.Kind, r.Name, r.Agent)
	if err != nil {
		return err
	}
	if current == nil || *current != r.ResourceConflict {
		return errors.New("本机资源已变化，未处理，请重新检查")
	}
	a := store.Agent(r.Agent)
	root := filepath.Join(store.Root, "backups", "conflicts", a.ID)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(root, r.Kind+"-*")
	if err != nil {
		return err
	}
	if r.Kind == "skills" {
		// Rename the directory or the link itself, never traverse and delete its target.
		at := filepath.Join(a.Skills, r.Name)
		if !isLink(at) {
			for _, entry := range store.Lib.Skills {
				if source := entry.Source; source != nil && source.Kind == "local" && pathHasPrefix(resolveRealPath(source.Dir), resolveRealPath(at)) {
					return errors.New("该目录是已安装 Skill 的更新来源，已保留原目录")
				}
			}
		}
		return os.Rename(at, filepath.Join(dir, r.Name))
	}
	data, err := os.ReadFile(a.MCP.Path)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.Base(a.MCP.Path)), data, 0o600); err != nil {
		return err
	}
	if r.Action == "replace" {
		entry := store.Server(r.Name)
		if entry == nil || !entry.Agents.Has(r.Agent) {
			return errors.New("缺少要分配的 MCP 服务")
		}
		switch state := store.ServerState(entry, *a); state.Kind {
		case StateUnsupported:
			return fmt.Errorf("该 Agent 无法使用此配置：%s", state.Reason)
		case StatePaused:
			_, err = WriteMCP(a.MCP, nil, []string{r.Name})
			return err
		}
		// Claim ownership only after the atomic write succeeds.
		if _, err := WriteMCP(a.MCP, []*Server{&entry.Server}, nil); err != nil {
			return err
		}
		ap := store.Lib.Applied[a.ID]
		if ap.MCP == nil {
			ap.MCP = NewStringSet()
		}
		ap.MCP.Add(r.Name)
		store.Lib.Applied[a.ID] = ap
		return nil
	}
	_, err = WriteMCP(a.MCP, nil, []string{r.Name})
	return err
}
