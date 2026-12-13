package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func decodeResolutions(params map[string]json.RawMessage) ([]ConflictResolution, error) {
	var resolutions []ConflictResolution
	if raw, ok := params["resolutions"]; ok {
		if err := json.Unmarshal(raw, &resolutions); err != nil || resolutions == nil {
			return nil, errors.New("无效的冲突处理清单")
		}
	}
	return resolutions, nil
}

// An existing library entry is authoritative. Otherwise one of the unmanaged
// copies is selected as the import source; choices apply only to other copies.
func (s *Service) resolveAgentImport(store *Store, home, kind, name string, params map[string]json.RawMessage) (any, error) {
	if err := ValidName(name); err != nil {
		return nil, err
	}
	choices, err := decodeResolutions(params)
	if err != nil {
		return nil, err
	}
	var agents StringSet
	switch kind {
	case "mcp":
		if e := store.Server(name); e != nil {
			agents = e.Agents.Clone()
		}
	case "skills":
		if e := store.Skill(name); e != nil {
			agents = e.Agents.Clone()
		}
	default:
		return nil, errors.New("未知的资源类型")
	}
	managed := agents != nil
	source := optParamStr(params, "sourceDigest")
	if (managed && source != nil) || (!managed && source == nil) {
		return nil, errors.New("资源库已变化，请重新选择来源")
	}
	var from *Agent
	var conflicts []ResourceConflict
	for _, a := range store.Detected() {
		c, err := conflictAt(store, kind, name, a.ID)
		if err != nil {
			return nil, err
		}
		if c == nil {
			continue
		}
		if source != nil && *source == c.Digest {
			from = store.Agent(a.ID)
		} else {
			conflicts = append(conflicts, *c)
		}
	}
	if len(conflicts) == 0 || (!managed && from == nil) {
		return nil, errors.New("来源或冲突项已变化，请重新读取")
	}
	if err := validateResolutions(conflicts, choices); err != nil {
		return nil, err
	}
	if !managed {
		agents = NewStringSet(from.ID)
	}
	for _, r := range choices {
		if r.Action == "replace" {
			agents.Add(r.Agent)
		} else {
			agents.Delete(r.Agent)
		}
	}
	if kind == "mcp" {
		var server Server
		if managed {
			server = store.Server(name).Server
		} else {
			entries, err := ReadMCP(from.MCP)
			if err != nil {
				return nil, err
			}
			server = entries[name]
			if server.Name != name {
				return nil, errors.New("无法读取选中的 MCP 服务")
			}
		}
		for _, r := range choices {
			if r.Action == "replace" {
				if _, err := ValidateTargets(kind, []string{r.Agent}, store, &server); err != nil {
					return nil, err
				}
			}
		}
		if !managed {
			if err := store.ImportServer(FoundServer{Server: server, Agents: []string{from.ID}}); err != nil {
				return nil, err
			}
		}
		store.Server(name).Agents = agents
	} else {
		if !managed {
			if SanitizeSkillName(name) != name {
				return nil, errors.New("请先将本机 Skill 目录改为规范名称")
			}
			path := filepath.Join(from.Skills, name)
			data, err := os.ReadFile(filepath.Join(path, "SKILL.md"))
			if err != nil {
				return nil, err
			}
			meta := ParseSkillMeta(string(data))
			if err := store.ImportSkill(FoundSkill{Name: name, Description: meta.Description, At: []FoundSkillAt{{Agent: from.ID, Path: path}}}); err != nil {
				return nil, err
			}
		}
		store.Skill(name).Agents = agents
	}
	if err := store.Save(); err != nil {
		return nil, err
	}
	return s.syncConflicts(store, home, choices, fmt.Sprintf("已处理 %s 的同名冲突", name))
}

func (s *Service) syncConflicts(store *Store, home string, choices []ConflictResolution, message string) (any, error) {
	var local Report
	resolveLocalConflicts(store, choices, &local)
	report, err := store.syncAndSave(nil)
	if err != nil {
		return nil, err
	}
	report.Changed += local.Changed
	report.Issues = append(local.Issues, report.Issues...)
	return s.buildMutationResult(store, home, report, message, nil), nil
}

func validateInstallConflicts(store *Store, picked []FoundSkillFile, targets StringSet, replacements []SkillReplacement, choices []ConflictResolution) error {
	replacing := NewStringSet()
	for _, r := range replacements {
		replacing.Add(r.Name)
	}
	seen := NewStringSet()
	var skills []SkillEntry
	for _, f := range picked {
		name := f.Name()
		if seen.Has(name) {
			continue
		}
		seen.Add(name)
		agents := targets.Clone()
		if e := store.Skill(name); e != nil {
			// Generated aliases already avoid occupied destinations.
			if !replacing.Has(name) {
				continue
			}
			for id := range e.Agents {
				agents.Add(id)
			}
		}
		skills = append(skills, SkillEntry{Name: name, Agents: agents})
	}
	conflicts, err := resourceConflicts(store, nil, skills)
	if err != nil {
		return err
	}
	if err := validateResolutions(conflicts, choices); err != nil {
		return err
	}
	for _, r := range choices {
		if r.Action == "keep" {
			continue
		}
		at := filepath.Join(store.Agent(r.Agent).Skills, r.Name)
		for _, f := range picked {
			if pathHasPrefix(resolveRealPath(f.Dir), resolveRealPath(at)) {
				return errors.New("不能移除正在导入的来源目录，请保留本机项或从资源库导入管理")
			}
		}
	}
	return nil
}
