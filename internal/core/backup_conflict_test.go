package core

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const backupConflictLocalMCP = `{"numStartups":3,"mcpServers":{"unrelated":{"type":"stdio","command":"other"},"portable":{"type":"stdio","command":"local-tool","startup_timeout_sec":30}}}`
const backupConflictLocalSkill = "---\nname: portable\ndescription: Local portable skill\n---\nLocal-only payload.\n"

type backupConflictFixture struct {
	home, path, mcpPath, skillPath string
	store                          *Store
	backup                         *portableBackup
}

func newBackupConflictFixture(t *testing.T) backupConflictFixture {
	t.Helper()
	home := t.TempDir()
	store, err := OpenStore(EnvRooted(home), filepath.Join(home, ".siu"))
	if err != nil {
		t.Fatal(err)
	}
	claude := store.Agent("claude")
	f := backupConflictFixture{
		home: home, path: filepath.Join(home, "restore.json"), store: store,
		mcpPath: claude.MCP.Path, skillPath: filepath.Join(claude.Skills, "portable"),
	}
	writeBackupConflictFile(t, f.mcpPath, backupConflictLocalMCP)
	writeBackupConflictFile(t, filepath.Join(f.skillPath, "SKILL.md"), backupConflictLocalSkill)
	if err := os.MkdirAll(store.Agent("codex").Home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	f.backup, _, err = loadBackupFile(filepath.Join("testdata", "siu-backup-v1.json"), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range f.backup.MCP {
		if entry.Server.Name == "portable" {
			entry.Agents.Add("codex")
		}
	}
	f.writeBackup(t, f.path)
	return f
}

func writeBackupConflictFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f backupConflictFixture) writeBackup(t *testing.T, path string) string {
	t.Helper()
	raw, err := encodeBackup(f.backup)
	if err != nil {
		t.Fatal(err)
	}
	writeBackupConflictFile(t, path, string(raw))
	return backupDigest(raw)
}

func (f backupConflictFixture) preview(t *testing.T) BackupPreview {
	t.Helper()
	preview, err := previewBackupConflicts(f.store, f.home, f.path, false)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, conflict := range preview.Conflicts {
		if conflict.Name != "portable" || conflict.Agent != "claude" || conflict.Digest == "" {
			t.Fatalf("unexpected conflict identity: %+v", conflict)
		}
		kinds = append(kinds, conflict.Kind)
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []string{"mcp", "skills"}) {
		t.Fatalf("conflicts = %+v, want one MCP and one skill conflict", preview.Conflicts)
	}
	return preview
}

func (f backupConflictFixture) assertReadOnly(t *testing.T) {
	t.Helper()
	before := snapshotBackupConflictTree(t, f.home)
	library, err := json.Marshal(f.store.Lib)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		after := snapshotBackupConflictTree(t, f.home)
		for path, value := range before {
			if got, ok := after[path]; !ok || got != value {
				t.Errorf("operation modified or removed %s", path)
			}
		}
		for path := range after {
			if _, ok := before[path]; !ok {
				t.Errorf("operation created %s", path)
			}
		}
		current, err := json.Marshal(f.store.Lib)
		if err != nil || string(current) != string(library) {
			t.Errorf("operation changed the in-memory library: %s (%v)", current, err)
		}
	})
}

type backupConflictFile struct {
	mode fs.FileMode
	data string
}

func snapshotBackupConflictTree(t *testing.T, root string) map[string]backupConflictFile {
	t.Helper()
	files := map[string]backupConflictFile{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		file := backupConflictFile{mode: info.Mode()}
		switch {
		case info.Mode().IsRegular():
			raw, readErr := os.ReadFile(path)
			file.data, err = string(raw), readErr
		case info.Mode()&os.ModeSymlink != 0:
			file.data, err = os.Readlink(path)
		}
		files[path] = file
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestBackupConflictPreview(t *testing.T) {
	f := newBackupConflictFixture(t)
	missingCommand := filepath.Join(f.home, "missing-executable")
	for i := range f.backup.MCP {
		if entry := &f.backup.MCP[i]; entry.Server.Name == "portable" {
			entry.Server.Command = missingCommand
			entry.Agents.Add("gemini")
		}
	}
	digest := f.writeBackup(t, f.path)
	f.assertReadOnly(t)
	preview := f.preview(t)
	if preview.Digest != digest || preview.MCP != 2 || preview.Skills != 1 {
		t.Errorf("unexpected preview summary: %+v", preview)
	}
	issues := strings.Join(preview.Issues, "\n")
	if len(preview.Issues) != 2 || !strings.Contains(issues, missingCommand) || !strings.Contains(issues, "Gemini CLI isn't installed") {
		t.Errorf("want only the missing command and unavailable agent warnings, got %v", preview.Issues)
	}
	again := f.preview(t)
	if !slices.Equal(preview.Conflicts, again.Conflicts) {
		t.Errorf("unchanged conflicts varied across previews: %+v, %+v", preview.Conflicts, again.Conflicts)
	}
}

func TestBackupConflictPreviewWarnsAboutUnresolvableSkillBlocker(t *testing.T) {
	f := newBackupConflictFixture(t)
	if err := os.Remove(filepath.Join(f.skillPath, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	writeBackupConflictFile(t, filepath.Join(f.skillPath, "other.txt"), "Unrelated directory")
	f.assertReadOnly(t)
	preview, err := previewBackupConflicts(f.store, f.home, f.path, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Conflicts) != 1 || preview.Conflicts[0].Kind != "mcp" {
		t.Errorf("want only the MCP conflict, got %+v", preview.Conflicts)
	}
	if len(preview.Issues) != 1 || !strings.Contains(preview.Issues[0], "already has its own") {
		t.Errorf("want the skill blocker warning, got %v", preview.Issues)
	}
}

func TestBackupConflictLegacyBehavior(t *testing.T) {
	t.Run("MCP collision blocks preview, import and auto-restore", func(t *testing.T) {
		f := newBackupConflictFixture(t)
		path := filepath.Join(f.store.Root, "config.json")
		digest := f.writeBackup(t, path)
		f.assertReadOnly(t)
		if _, err := PreviewBackup(f.store, f.home, path); err == nil || !strings.Contains(err.Error(), "already has its own server") {
			t.Errorf("legacy preview error = %v, want the MCP collision", err)
		}
		if _, err := ImportBackup(f.store, f.home, path, digest); err == nil || !strings.Contains(err.Error(), "already has its own server") {
			t.Errorf("legacy import error = %v, want the MCP collision", err)
		}
		if _, err := ApplyDefaultBackup(f.store, f.home); err == nil || !strings.Contains(err.Error(), "already has its own server") {
			t.Errorf("auto-restore error = %v, want the MCP collision", err)
		}
	})

	t.Run("skill collision warns and stays in place", func(t *testing.T) {
		f := newBackupConflictFixture(t)
		writeBackupConflictFile(t, f.mcpPath, `{"mcpServers":{}}`)
		path := filepath.Join(f.store.Root, "config.json")
		digest := f.writeBackup(t, path)
		preview, err := PreviewBackup(f.store, f.home, path)
		if err != nil || preview.Digest != digest || len(preview.Conflicts) != 0 ||
			!strings.Contains(strings.Join(preview.Issues, "\n"), "already has its own") {
			t.Fatalf("legacy preview = %+v, %v, want only a skill collision warning", preview, err)
		}
		restored, err := ApplyDefaultBackup(f.store, f.home)
		if err != nil || restored == nil || restored.Digest != digest || len(restored.Report.Issues) == 0 {
			t.Fatalf("auto-restore = %+v, %v, want success with a skill warning", restored, err)
		}
		if raw, err := os.ReadFile(filepath.Join(f.skillPath, "SKILL.md")); err != nil || string(raw) != backupConflictLocalSkill {
			t.Errorf("legacy restore changed the local skill: %q, %v", raw, err)
		}
		if entry := f.store.Skill("portable"); entry == nil || !entry.Agents.Has("claude") {
			t.Errorf("legacy restore dropped the skill assignment: %+v", entry)
		}
		if again, err := ApplyDefaultBackup(f.store, f.home); again != nil || err != nil {
			t.Errorf("second auto-restore = %+v, %v, want already applied", again, err)
		}
	})
}

func TestBackupConflictResolutionChoices(t *testing.T) {
	for _, action := range []string{"keep", "replace", "delete"} {
		t.Run(action, func(t *testing.T) {
			f := newBackupConflictFixture(t)
			// An older sync backup must not stand in for a copy of the current resource.
			writeBackupConflictFile(t, filepath.Join(f.store.Root, "backups", "claude", filepath.Base(f.mcpPath)), `{"mcpServers":{}}`)
			preview := f.preview(t)
			restored, err := importBackupWithResolutions(f.store, f.home, f.path, preview.Digest, false, backupConflictChoices(preview, action))
			if err != nil || restored.Digest != preview.Digest || len(restored.Report.Issues) != 0 {
				t.Fatalf("restore %s = %+v, %v", action, restored, err)
			}
			if _, err := os.Stat(restored.Saved); err != nil {
				t.Errorf("managed safety backup is missing: %v", err)
			}
			wantAssigned := action == "replace"
			mcp, skill := f.store.Server("portable"), f.store.Skill("portable")
			if mcp == nil || mcp.Agents.Has("claude") != wantAssigned || !mcp.Agents.Has("codex") {
				t.Errorf("unexpected MCP assignments: %+v", mcp)
			}
			if skill == nil || skill.Agents.Has("claude") != wantAssigned || !skill.Agents.Has("agents") {
				t.Errorf("unexpected skill assignments: %+v", skill)
			}
			applied := f.store.Lib.Applied["claude"]
			if applied.MCP.Has("portable") != wantAssigned || applied.Skills.Has("portable") != wantAssigned {
				t.Errorf("unexpected applied ownership: %+v", applied)
			}
			servers, err := ReadMCP(f.store.Agent("claude").MCP)
			if err != nil {
				t.Fatal(err)
			}
			if servers["unrelated"].Command != "other" {
				t.Errorf("unrelated MCP entry changed: %+v", servers)
			}
			localSkill := filepath.Join(f.skillPath, "SKILL.md")
			switch action {
			case "keep":
				raw, err := os.ReadFile(localSkill)
				if servers["portable"].Command != "local-tool" || err != nil || string(raw) != backupConflictLocalSkill {
					t.Errorf("keep changed local resources: MCP %+v, skill %q (%v)", servers["portable"], raw, err)
				}
			case "replace":
				if servers["portable"].Command != "npx" || !LinksTo(f.skillPath, f.store.SkillDir("portable")) {
					t.Errorf("replace did not sync backup resources: MCP %+v, skill at %s", servers["portable"], f.skillPath)
				}
			case "delete":
				_, serverExists := servers["portable"]
				if _, err := os.Lstat(f.skillPath); serverExists || !os.IsNotExist(err) {
					t.Errorf("delete left local resources: MCP exists = %v, skill stat error = %v", serverExists, err)
				}
			}
			if action != "keep" {
				files := snapshotBackupConflictTree(t, filepath.Join(f.store.Root, "backups"))
				hasMCP, hasSkill := false, false
				for _, file := range files {
					hasMCP = hasMCP || file.data == backupConflictLocalMCP
					hasSkill = hasSkill || file.data == backupConflictLocalSkill
				}
				if !hasMCP || !hasSkill {
					t.Errorf("%s did not preserve both local resources in backups: MCP = %v, skill = %v", action, hasMCP, hasSkill)
				}
			}
		})
	}
}

func TestBackupConflictFailedReplacementPreservesLocalMCP(t *testing.T) {
	f := newBackupConflictFixture(t)
	blockedPath := filepath.Join(f.store.Root, "backups", "conflicts")
	writeBackupConflictFile(t, blockedPath, "Blocks local conflict backup")
	preview := f.preview(t)
	choices := backupConflictChoices(preview, "keep")
	for i := range choices {
		if choices[i].Kind == "mcp" {
			choices[i].Action = "replace"
		}
	}
	restored, err := importBackupWithResolutions(f.store, f.home, f.path, preview.Digest, false, choices)
	if err != nil || restored.Digest != preview.Digest {
		t.Fatalf("restore = %+v, %v, want saved desired state", restored, err)
	}
	if !strings.Contains(strings.Join(restored.Report.Issues, "\n"), blockedPath) {
		t.Errorf("restore did not surface the local backup error: %v", restored.Report.Issues)
	}
	if raw, err := os.ReadFile(f.mcpPath); err != nil || string(raw) != backupConflictLocalMCP {
		t.Errorf("failed replacement changed the local MCP config: %q, %v", raw, err)
	}
	if f.store.Lib.Applied["claude"].MCP.Has("portable") {
		t.Error("failed replacement claimed ownership of the local MCP server")
	}
	codex, err := ReadMCP(f.store.Agent("codex").MCP)
	if err != nil || codex["portable"].Command != "npx" {
		t.Errorf("unblocked Codex assignment did not sync: %+v, %v", codex, err)
	}
}

func backupConflictChoices(preview BackupPreview, action string) []ConflictResolution {
	var choices []ConflictResolution
	for _, conflict := range preview.Conflicts {
		choices = append(choices, ConflictResolution{ResourceConflict: conflict, Action: action})
	}
	return choices
}

func TestBackupConflictResolutionRejectionIsReadOnly(t *testing.T) {
	for _, name := range []string{"changed backup", "changed MCP", "changed skill", "missing", "partial", "duplicate", "unknown destination", "invalid action"} {
		t.Run(name, func(t *testing.T) {
			f := newBackupConflictFixture(t)
			preview := f.preview(t)
			choices := backupConflictChoices(preview, "replace")
			switch name {
			case "changed backup":
				f.backup.ExportedAt++
				f.writeBackup(t, f.path)
			case "changed MCP":
				writeBackupConflictFile(t, f.mcpPath, strings.Replace(backupConflictLocalMCP, `"startup_timeout_sec":30`, `"startup_timeout_sec":31`, 1))
			case "changed skill":
				writeBackupConflictFile(t, filepath.Join(f.skillPath, "asset.txt"), "Added after preview")
			case "missing":
				choices = nil
			case "partial":
				choices = choices[:1]
			case "duplicate":
				choices = append(choices, choices[0])
			case "unknown destination":
				choices[1].Agent = "codex"
			case "invalid action":
				choices[1].Action = "overwrite"
			}
			f.assertReadOnly(t)
			if _, err := importBackupWithResolutions(f.store, f.home, f.path, preview.Digest, false, choices); err == nil {
				t.Fatal("restore unexpectedly accepted the submitted choices")
			}
		})
	}
}
