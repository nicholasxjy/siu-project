package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Bind the choice to every local copy and to the managed entry, including its
// assignments. The individual digests already cover kind, name, agent and path.
func importGroupDigest(store *Store, kind, name string, group []ResourceConflict) (digest, skillHash string, err error) {
	var managed any
	if kind == "mcp" {
		managed = store.Server(name)
	} else if entry := store.Skill(name); entry != nil {
		managed = entry
		dir := store.SkillDir(name)
		if !isFile(filepath.Join(dir, "SKILL.md")) || isLink(dir) {
			return "", "", fmt.Errorf("无法读取资源库中的 Skill %s，请检查目录", name)
		}
		// The installed hash in library.json may predate a manual file edit.
		skillHash, err = hashSkillPayload(dir, nil)
		if err != nil {
			return "", "", err
		}
	}
	digests := NewStringSet()
	for _, c := range group {
		digests.Add(c.Digest)
	}
	raw, err := json.Marshal([]any{managed, skillHash, digests})
	if err != nil {
		return "", "", err
	}
	return backupDigest(raw), skillHash, nil
}

// resolveImportGroup handles the desktop's single choice. Only the core derives
// the removals, and only from the exact group the user saw.
func (s *Service) resolveImportGroup(store *Store, home, kind, name string, params map[string]json.RawMessage) (any, error) {
	if err := ValidName(name); err != nil {
		return nil, err
	}
	keep, err := paramStr(params, "keep")
	if err != nil || keep == "" || params["resolutions"] != nil || params["sourceDigest"] != nil {
		return nil, errors.New("请选择一个要保留的版本")
	}
	digest, err := paramStr(params, "groupDigest")
	if err != nil || digest == "" {
		return nil, errors.New("缺少冲突信息，请刷新后重新选择")
	}
	var assigned StringSet
	switch kind {
	case "mcp":
		if entry := store.Server(name); entry != nil {
			assigned = entry.Agents.Clone()
		}
	case "skills":
		if entry := store.Skill(name); entry != nil {
			assigned = entry.Agents.Clone()
		}
	default:
		return nil, errors.New("未知的资源类型")
	}
	var group []ResourceConflict
	var source *localConflict
	var removals []ConflictResolution
	detected := store.Detected()
	for _, a := range detected {
		c, err := readLocalConflict(store, kind, name, a.ID)
		if err != nil {
			return nil, err
		}
		if c == nil {
			continue
		}
		group = append(group, c.ResourceConflict)
		assigned.Delete(a.ID)
		if keep == a.ID {
			source = c
		} else {
			removals = append(removals, ConflictResolution{ResourceConflict: c.ResourceConflict, Action: "delete"})
		}
	}
	current, skillHash, err := importGroupDigest(store, kind, name, group)
	if err != nil {
		return nil, err
	}
	managed := assigned != nil
	validChoice := source != nil || (keep == "library" && managed)
	if !validChoice || len(group) == 0 || (!managed && len(group) < 2) || digest != current {
		return nil, errors.New("冲突版本或分配已变化，请刷新后重新选择")
	}
	if source != nil && len(assigned) > 0 {
		return nil, fmt.Errorf("请先调整以下 Agent 的分配，再替换资源库版本：%s", strings.Join(assigned.Sorted(), "、"))
	}

	if err := store.checkImportDestinations(detected, kind, group); err != nil {
		return nil, err
	}

	actions := removals
	if source != nil {
		adopt := ConflictResolution{ResourceConflict: source.ResourceConflict, Action: "replace"}
		actions = append([]ConflictResolution{adopt}, removals...)
	}
	if kind == "skills" {
		if err := orderSkillLinks(store, actions); err != nil {
			return nil, err
		}
	}

	// Persist the chosen content before touching any local copy.
	if source == nil {
		applyConflictChoices(store.Lib.MCP, store.Lib.Skills, removals)
		if err := store.Save(); err != nil {
			return nil, err
		}
	} else if err := store.saveImportSource(*source, skillHash); err != nil {
		return nil, err
	}
	var report Report
	for _, action := range actions {
		resolveLocalConflicts(store, []ConflictResolution{action}, &report)
		if len(report.Issues) > 0 {
			break
		}
		if action.Action == "delete" {
			if !store.releaseImportOwnership(action) {
				continue
			}
		} else if kind == "skills" {
			a := store.Agent(action.Agent)
			store.syncSkills(*a, a.Skills, NewStringSet(name), &report)
		}
		// Commit each ownership change even if a later backup or removal fails.
		if err := store.Save(); err != nil {
			return nil, err
		}
		if len(report.Issues) > 0 {
			break
		}
	}
	message := fmt.Sprintf("已解决 %s 的同名冲突", name)
	if len(report.Issues) > 0 {
		message = fmt.Sprintf("%s 的冲突未完全解决", name)
	}
	return s.buildMutationResult(store, home, report, message, nil), nil
}

// A Skill link may point to another candidate. Move links before their targets
// so each digest can still be verified against the original payload.
func orderSkillLinks(store *Store, actions []ConflictResolution) error {
	// Intermediate links need not be candidates. Bound the walk independently
	// in case a link changes after scanning or aliases hide a cycle.
	const maxHops = 255
	depth := make(map[string]int)
	for _, action := range actions {
		at := filepath.Join(store.Agent(action.Agent).Skills, action.Name)
		seen := NewStringSet()
		for {
			target, err := os.Readlink(at)
			if err != nil {
				if info, statErr := os.Lstat(at); statErr != nil || !info.IsDir() {
					return fmt.Errorf("无法检查 Skill 链接 %s：%w", at, err)
				}
				break
			}
			if seen.Has(at) || len(seen) >= maxHops {
				return fmt.Errorf("%s 的 Skill %s 链接存在循环或层级过深，请检查后重试", action.Agent, action.Name)
			}
			seen.Add(at)
			if !filepath.IsAbs(target) {
				// Resolve the parent before Join cleans any ".." components.
				parent, err := resolveSkillDir(filepath.Dir(at))
				if err != nil {
					return err
				}
				target = filepath.Join(parent, target)
			}
			at = target
		}
		depth[action.Agent] = len(seen)
	}
	sort.SliceStable(actions, func(i, j int) bool {
		return depth[actions[i].Agent] > depth[actions[j].Agent]
	})
	return nil
}

// A formerly managed Skill can be replaced with a real directory outside
// Siu. After removing it we must not claim a new link at that path.
func (s *Store) releaseImportOwnership(action ConflictResolution) bool {
	ap := s.Lib.Applied[action.Agent]
	names := ap.Skills
	if action.Kind == "mcp" {
		names = ap.MCP
	}
	if !names.Has(action.Name) {
		return false
	}
	names.Delete(action.Name)
	if len(ap.Skills) == 0 && len(ap.MCP) == 0 {
		delete(s.Lib.Applied, action.Agent)
	}
	return true
}

// WriteMCP follows links to the file. Skill cleanup renames a single named
// entry, so compare the parent directories without following the final link.
func (s *Store) checkImportDestinations(agents []Agent, kind string, group []ResourceConflict) error {
	conflicting := NewStringSet()
	for _, c := range group {
		conflicting.Add(c.Agent)
	}
	type destination struct {
		info     os.FileInfo
		name     string
		conflict bool
	}
	var seen []destination
	if kind == "skills" {
		if info, err := os.Stat(s.SkillsDir()); err == nil {
			seen = append(seen, destination{info: info, name: "Siu 资源库"})
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, a := range agents {
		var path string
		switch {
		case kind == "mcp" && a.MCP != nil:
			path = a.MCP.Path
		case kind == "skills" && a.Skills != "":
			path = a.Skills
		default:
			continue
		}
		conflict := conflicting.Has(a.ID)
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) && !conflict {
			continue
		}
		if err != nil {
			return err
		}
		for _, other := range seen {
			if (conflict || other.conflict) && os.SameFile(info, other.info) {
				return fmt.Errorf("%s 和 %s 共用同一路径，无法单独清理，请先检查配置", a.Name, other.name)
			}
		}
		seen = append(seen, destination{info: info, name: a.Name, conflict: conflict})
	}
	return nil
}

// After a pause the Agent entry is gone, so even fields merged into an
// existing file must be reproducible from the portable Server alone.
func checkImportMCP(format McpFormat, c localConflict) error {
	if c.rawMCP == nil {
		return errors.New("无法读取选中的 MCP 配置")
	}
	encoded := EncodeMCP(format, &c.server)
	// Encoding a Copilot server always adds an explicit tools: ["*"].
	if format == FormatCopilot && !c.rawMCP.Has("tools") {
		return errors.New("所选 MCP 未声明 tools，导入会授权全部工具，无法无损保留原配置")
	}
	for _, field := range c.rawMCP.Entries {
		value, ok := encoded.Get(field.Key)
		if ok && orderedEqual(field.Value, value) {
			continue
		}
		// Optional empty dictionaries are omitted by some Agent encoders.
		if !ok && (field.Key == "env" || field.Key == "environment" || field.Key == "headers" || field.Key == "http_headers") {
			if obj, ok := field.Value.(*OrderedObject); ok && obj.Len() == 0 {
				continue
			}
		}
		// Only name known configuration keys. Never include credential values.
		switch field.Key {
		case "tools", "enabled_tools", "disabled_tools", "bearer_token_env_var", "env_http_headers", "enabled":
			return fmt.Errorf("所选 MCP 的 %s 字段无法在同步或重新启用后无损保留，未导入", field.Key)
		}
		return errors.New("资源库无法无损保留所选 MCP 的全部配置，未导入。请检查工具权限、认证或其他专用字段")
	}
	return nil
}

// CopyDir and hashSkillPayload both omit directory links and special files.
// Resolve the source directory itself, but never traverse nested links.
func checkImportSkillPayload(dir string) error {
	root, err := resolveSkillDir(dir)
	if err != nil {
		return err
	}
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !isCopyableFile(path, entry.Type()) {
			return fmt.Errorf("无法无损导入 Skill，目录链接或特殊文件 %s 无法复制，请先处理该文件", path)
		}
		return nil
	})
}

func (s *Store) saveImportSource(c localConflict, managedHash string) error {
	a := s.Agent(c.Agent)
	agents := NewStringSet(c.Agent)
	if c.Kind == "mcp" {
		server := c.server
		if server.Name != c.Name {
			return errors.New("无法读取选中的 MCP 服务")
		}
		if err := checkImportMCP(a.MCP.Format, c); err != nil {
			return err
		}
		if _, err := ValidateTargets(c.Kind, agents.Sorted(), s, &server); err != nil {
			return err
		}
		if entry := s.Server(c.Name); entry != nil {
			previous := *entry
			if err := s.EditServer(c.Name, server); err != nil {
				return err
			}
			if err := s.backupManagedServer(previous); err != nil {
				return err
			}
			entry.Agents, entry.Origin = agents, "import"
		} else if err := s.AddServer(server, agents, "import"); err != nil {
			return err
		}
		return s.Save()
	}

	if SanitizeSkillName(c.Name) != c.Name {
		return errors.New("请先将本机 Skill 目录改为规范名称")
	}
	path := filepath.Join(a.Skills, c.Name)
	if err := checkImportSkillPayload(path); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(path, "SKILL.md"))
	if err != nil {
		return err
	}
	// Agent imports use the directory name, even if the YAML names an alias.
	meta := ParseSkillMeta(string(data))
	meta.Name = c.Name
	file := FoundSkillFile{Path: c.Name, Dir: path, Meta: meta}
	var replacements []SkillReplacement
	if entry := s.Skill(c.Name); entry != nil {
		// The installer verifies the previewed hash again before moving the directory.
		entry.Hash = managedHash
		replacements = append(replacements, SkillReplacement{Path: file.Path, Name: c.Name, Hash: managedHash})
	}
	_, err = s.installSkills([]FoundSkillFile{file}, func(FoundSkillFile) *Source { return nil }, agents, replacements, func() error {
		entry := s.Skill(c.Name)
		if entry == nil || entry.Hash != c.skillHash {
			return errors.New("选中的 Skill 内容或目标目录已变化，请刷新后重新选择")
		}
		entry.Agents = agents
		return s.Save()
	})
	return err
}

func (s *Store) backupManagedServer(entry McpEntry) error {
	raw, err := marshalPrettyJSON(entry)
	if err != nil {
		return err
	}
	dir, err := conflictBackupDir(s.Root, "library", "mcp")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "server.json"), raw, 0o600)
}
