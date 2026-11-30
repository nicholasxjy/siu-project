package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeSkillVersionFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readSkillVersionFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func installSkillVersionFixture(t *testing.T, svc *Service, dir string) {
	t.Helper()
	scan := callOK(t, svc, "scan_skills", map[string]any{"source": dir})
	callOK(t, svc, "install_skills", map[string]any{
		"token": scan["token"], "paths": []string{""}, "agents": []string{"claude"},
	})
	callOK(t, svc, "release_scan", map[string]any{"token": scan["token"]})
}

func requireSkillVersionHash(t *testing.T, svc *Service, params map[string]any, wantVersion string) string {
	t.Helper()
	data := callOK(t, svc, "skill_version", params)
	if got, present := data["version"]; (wantVersion == "" && present) || (wantVersion != "" && got != wantVersion) {
		t.Errorf("skill_version %v returned version %v (present: %t), want %q (omitted if empty)", params, got, present, wantVersion)
	}
	hash, ok := data["hash"].(string)
	if !ok || hash == "" {
		t.Fatalf("skill_version %v returned invalid hash: %v", params, data)
	}
	return hash
}

func TestServiceSkillVersionTracksCompanionFileChanges(t *testing.T) {
	svc, home := newBatchSkillService(t)
	src := filepath.Join(home, "sources", "example")
	const header = "---\nname: example\nversion: 1.2.3\n---\nExample skill\n"
	companion := filepath.Join("references", "guide.md")
	writeSkillVersionFile(t, filepath.Join(src, "SKILL.md"), header)
	writeSkillVersionFile(t, filepath.Join(src, companion), "original guide\n")
	installSkillVersionFixture(t, svc, src)

	installed := map[string]any{"name": "example"}
	latest := map[string]any{"name": "example", "latest": true}
	before := batchSkillEntries(t, callOK(t, svc, "snapshot", nil))
	libraryPath := filepath.Join(home, ".siu", "library.json")
	libraryBefore := readSkillVersionFile(t, libraryPath)
	originalHash := requireSkillVersionHash(t, svc, installed, "1.2.3")
	if got := requireSkillVersionHash(t, svc, latest, "1.2.3"); got != originalHash {
		t.Fatalf("fresh source hash = %q, want installed hash %q", got, originalHash)
	}

	writeSkillVersionFile(t, filepath.Join(src, companion), "updated guide\n")
	latestHash := requireSkillVersionHash(t, svc, latest, "1.2.3")
	if latestHash == originalHash {
		t.Error("changing a nested companion file left the source hash unchanged")
	}
	if got := requireSkillVersionHash(t, svc, installed, "1.2.3"); got != originalHash {
		t.Errorf("installed hash after reading latest = %q, want %q", got, originalHash)
	}
	if got := requireSkillVersionHash(t, svc, map[string]any{"name": "example", "latest": false}, "1.2.3"); got != originalHash {
		t.Errorf("explicit latest=false hash = %q, want %q", got, originalHash)
	}
	if got := readSkillVersionFile(t, libraryPath); got != libraryBefore {
		t.Error("skill_version changed the persisted library")
	}
	if after := batchSkillEntries(t, callOK(t, svc, "snapshot", nil)); !reflect.DeepEqual(after, before) {
		t.Errorf("skill_version changed the skill snapshot from %v to %v", before, after)
	}
	installedDir := filepath.Join(home, ".siu", "skills", "example")
	if got := readSkillVersionFile(t, filepath.Join(installedDir, companion)); got != "original guide\n" {
		t.Errorf("skill_version changed the installed companion file to %q", got)
	}
	if got := readSkillVersionFile(t, filepath.Join(installedDir, "SKILL.md")); got != header {
		t.Errorf("skill_version changed the installed SKILL.md to %q", got)
	}
	if got := readSkillVersionFile(t, filepath.Join(src, companion)); got != "updated guide\n" {
		t.Errorf("skill_version changed the source companion file to %q", got)
	}

	callOK(t, svc, "update", map[string]any{"kind": "skills", "name": "example"})
	if got := requireSkillVersionHash(t, svc, installed, "1.2.3"); got != latestHash {
		t.Errorf("installed hash after update = %q, want prior latest hash %q", got, latestHash)
	}
	if got := requireSkillVersionHash(t, svc, latest, "1.2.3"); got != latestHash {
		t.Errorf("source hash after update = %q, want %q", got, latestHash)
	}
	if got := readSkillVersionFile(t, filepath.Join(installedDir, companion)); got != "updated guide\n" {
		t.Errorf("installed companion after update = %q, want updated guide", got)
	}

	writeSkillVersionFile(t, filepath.Join(src, "SKILL.md"), "---\nname: example\nversion: 1.2.4\n---\nExample skill\n")
	if got := requireSkillVersionHash(t, svc, latest, "1.2.4"); got == latestHash {
		t.Error("changing SKILL.md left the source hash unchanged")
	}
	if got := requireSkillVersionHash(t, svc, installed, "1.2.3"); got != latestHash {
		t.Errorf("installed hash after source version bump = %q, want %q", got, latestHash)
	}
}

func TestServiceSkillVersionUsesRecordedSourceForAlias(t *testing.T) {
	svc, home := newBatchSkillService(t)
	installBatchSkill(t, svc, home, "shared", "claude")
	src := filepath.Join(home, "second-source")
	const sourceHeader = "---\nname: shared\nmetadata:\n  version: '2025.04'\n---\nSecond source\n"
	writeSkillVersionFile(t, filepath.Join(src, "SKILL.md"), sourceHeader)
	installSkillVersionFixture(t, svc, src)

	const alias = "shared-2"
	installedBefore := callOK(t, svc, "skill_content", map[string]any{"name": alias})["content"].(string)
	if got := ParseSkillMeta(installedBefore).Name; got != alias {
		t.Fatalf("installed SKILL.md name = %q, want rewritten name %q", got, alias)
	}
	installedHash := requireSkillVersionHash(t, svc, map[string]any{"name": alias}, "2025.04")
	if got := requireSkillVersionHash(t, svc, map[string]any{"name": alias, "latest": true}, "2025.04"); got != installedHash {
		t.Errorf("unchanged alias source hash = %q, want installed hash %q", got, installedHash)
	}
	if got := readSkillVersionFile(t, filepath.Join(src, "SKILL.md")); got != sourceHeader {
		t.Errorf("reading the alias version changed its source SKILL.md to %q", got)
	}
	if got := callOK(t, svc, "skill_content", map[string]any{"name": alias})["content"]; got != installedBefore {
		t.Errorf("reading the alias version changed its installed SKILL.md to %q", got)
	}
}

func TestServiceSkillVersionUnversionedAndUnavailableSources(t *testing.T) {
	svc, home := newBatchSkillService(t)
	src := installBatchSkill(t, svc, home, "unversioned", "claude")
	writeBatchSkill(t, filepath.Join(home, ".claude", "skills", "imported"), "imported", "imported skill")
	callOK(t, svc, "import", map[string]any{"kind": "skills", "name": "imported"})

	installed := map[string]any{"name": "unversioned"}
	latest := map[string]any{"name": "unversioned", "latest": true}
	installedHash := requireSkillVersionHash(t, svc, installed, "")
	if got := requireSkillVersionHash(t, svc, latest, ""); got != installedHash {
		t.Errorf("unversioned source hash = %q, want installed hash %q", got, installedHash)
	}
	requireSkillVersionHash(t, svc, map[string]any{"name": "imported"}, "")
	if err := os.Rename(src, src+"-moved"); err != nil {
		t.Fatal(err)
	}
	before := batchSkillEntries(t, callOK(t, svc, "snapshot", nil))
	for _, name := range []string{"unversioned", "imported"} {
		if message := callErr(t, svc, "skill_version", map[string]any{"name": name, "latest": true}); message == "" {
			t.Errorf("skill_version latest for %q returned an empty error", name)
		}
	}
	if got := requireSkillVersionHash(t, svc, installed, ""); got != installedHash {
		t.Errorf("installed hash with missing source = %q, want %q", got, installedHash)
	}
	if after := batchSkillEntries(t, callOK(t, svc, "snapshot", nil)); !reflect.DeepEqual(after, before) {
		t.Errorf("failed version reads changed the skill snapshot from %v to %v", before, after)
	}
}
