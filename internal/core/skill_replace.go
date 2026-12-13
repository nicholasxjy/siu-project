package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SkillReplacement authorizes replacing a managed skill at the scanned path.
// Hash is the managed entry's hash when the replacement was chosen.
type SkillReplacement struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Hash string `json:"hash"`
}

func (s *Store) installAndSaveSkills(found []FoundSkillFile, sourceFn func(FoundSkillFile) *Source, agents StringSet, replacements []SkillReplacement, resolutions []ConflictResolution) ([]string, error) {
	return s.installSkills(found, sourceFn, agents, replacements, func() error {
		for _, r := range resolutions {
			if s.Skill(r.Name) == nil {
				return fmt.Errorf("%s 的安装名称已变化，请重新扫描", r.Name)
			}
		}
		applyConflictChoices(nil, s.Lib.Skills, resolutions)
		return s.Save()
	})
}

func (s *Store) skillReplacementTargets(found map[string]FoundSkillFile, replacements []SkillReplacement) (map[string]int, error) {
	if len(replacements) == 0 {
		return nil, nil
	}
	targets := make(map[string]int, len(replacements))
	names := NewStringSet()
	for _, replacement := range replacements {
		f, selected := found[replacement.Path]
		if !selected {
			return nil, fmt.Errorf("replacement path %q was not selected", replacement.Path)
		}
		if name := f.Name(); replacement.Name != name {
			return nil, fmt.Errorf("replacement name %q does not match scanned skill %q", replacement.Name, name)
		}
		if _, exists := targets[replacement.Path]; exists || names.Has(replacement.Name) {
			return nil, fmt.Errorf("duplicate replacement for skill %s", replacement.Name)
		}

		target := -1
		for i, entry := range s.Lib.Skills {
			if !strings.EqualFold(entry.Name, replacement.Name) {
				continue
			}
			if target >= 0 {
				return nil, fmt.Errorf("managed skill name %q is ambiguous", replacement.Name)
			}
			target = i
		}
		if target < 0 || s.Lib.Skills[target].Name != replacement.Name {
			return nil, fmt.Errorf("no managed skill called %s", replacement.Name)
		}
		if replacement.Hash == "" || s.Lib.Skills[target].Hash != replacement.Hash {
			return nil, fmt.Errorf("managed skill %s has changed since the scan", replacement.Name)
		}
		dst := s.SkillDir(replacement.Name)
		info, err := os.Lstat(dst)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() || isLink(dst) || !isFile(filepath.Join(dst, "SKILL.md")) {
			return nil, fmt.Errorf("%s is not a managed skill directory", dst)
		}
		if HashDir(dst) != replacement.Hash {
			return nil, fmt.Errorf("%s 的资源库文件已变化，请检查后再替换", replacement.Name)
		}
		targets[replacement.Path] = target
		names.Add(replacement.Name)
	}
	return targets, nil
}

type skillReplacementBackups struct {
	dir   string
	names []string
}

func (b *skillReplacementBackups) move(s *Store, name string) error {
	if b.dir == "" {
		skillsDir := s.SkillsDir()
		info, err := os.Lstat(skillsDir)
		if err != nil {
			return err
		}
		if !info.IsDir() || isLink(skillsDir) {
			return fmt.Errorf("%s is not a real directory", skillsDir)
		}
		parent := filepath.Join(s.Root, "backups", "skills", "managed")
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return err
		}
		b.dir, err = os.MkdirTemp(parent, "install-*")
		if err != nil {
			return err
		}
	}
	if err := os.Rename(s.SkillDir(name), filepath.Join(b.dir, name)); err != nil {
		return err
	}
	b.names = append(b.names, name)
	return nil
}

func (b *skillReplacementBackups) restore(s *Store, cause error) error {
	if b.dir == "" {
		return cause
	}
	restored := true
	for _, name := range b.names {
		old := filepath.Join(b.dir, name)
		if err := os.Rename(old, s.SkillDir(name)); err != nil {
			cause = errors.Join(cause, fmt.Errorf("previous skill retained at %s: %w", old, err))
			restored = false
		}
	}
	if restored {
		cause = errors.Join(cause, os.Remove(b.dir))
	}
	return cause
}
