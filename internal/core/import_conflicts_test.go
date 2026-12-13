package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func conflictService(t *testing.T) (*Service, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv(TestHomeVar, home)
	for _, dir := range []string{".claude", ".codex"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService("test")
	t.Cleanup(func() { _ = svc.Close() })
	return svc, home
}

func conflictFor(t *testing.T, obj map[string]any, id string) map[string]any {
	t.Helper()
	for _, raw := range obj["conflicts"].([]any) {
		c := raw.(map[string]any)
		if c["agent"] == id {
			return c
		}
	}
	t.Fatalf("no conflict on %s: %v", id, obj["conflicts"])
	return nil
}

func TestAgentConflictImportMCP(t *testing.T) {
	svc, home := conflictService(t)
	claude := filepath.Join(home, ".claude.json")
	codex := filepath.Join(home, ".codex", "config.toml")
	writeBackupConflictFile(t, claude, `{"other":42,"mcpServers":{"review":{"command":"original"},"other":{"command":"stay"}}}`)
	writeBackupConflictFile(t, codex, "[mcp_servers.review]\ncommand = 'chosen'\n")
	snap := callOK(t, svc, "snapshot", nil)
	params := map[string]any{"kind": "mcp", "name": "review"}
	callErr(t, svc, "import", params)
	c := conflictFor(t, snap, "claude")
	c["action"] = "keep"
	params["resolutions"] = []any{c}
	params["sourceDigest"] = conflictFor(t, snap, "codex")["digest"]
	res := callOK(t, svc, "import", params)
	snap = res["snapshot"].(map[string]any)
	if snap["mcp"].([]any)[0].(map[string]any)["command"] != "chosen" {
		t.Fatal("ignored selected source")
	}
	c = conflictFor(t, snap, "claude")
	delete(params, "sourceDigest")
	c["action"] = "delete"
	params["resolutions"] = []any{c}
	changed := `{"other":42,"mcpServers":{"review":{"command":"new-local"},"other":{"command":"stay"}}}`
	writeBackupConflictFile(t, claude, changed)
	callErr(t, svc, "import", params)
	if raw, _ := os.ReadFile(claude); string(raw) != changed {
		t.Fatal("stale choice modified the local configuration")
	}
	c = conflictFor(t, callOK(t, svc, "snapshot", nil), "claude")
	c["action"] = "delete"
	params["resolutions"] = []any{c}
	res = callOK(t, svc, "import", params)
	if raw, _ := os.ReadFile(claude); strings.Contains(string(raw), "review") || !strings.Contains(string(raw), "stay") || !strings.Contains(string(raw), "42") {
		t.Fatalf("unexpected MCP config %s", raw)
	}
	if raw, _ := os.ReadFile(codex); !strings.Contains(string(raw), "chosen") {
		t.Fatal("removed the source MCP")
	}
	if len(res["snapshot"].(map[string]any)["mcp"].([]any)) != 1 {
		t.Fatal("deleted the library copy")
	}
}

func TestAgentConflictReplaceSkill(t *testing.T) {
	svc, home := conflictService(t)
	claude := filepath.Join(home, ".claude", "skills", "review")
	codex := filepath.Join(home, ".codex", "skills", "review")
	writeBatchSkill(t, claude, "review", "selected")
	writeBatchSkill(t, codex, "review", "unmanaged")
	snap := callOK(t, svc, "snapshot", nil)
	c := conflictFor(t, snap, "codex")
	c["action"] = "replace"
	res := callOK(t, svc, "import", map[string]any{"kind": "skills", "name": "review", "sourceDigest": conflictFor(t, snap, "claude")["digest"], "resolutions": []any{c}})
	if issues := res["report"].(map[string]any)["issues"].([]any); len(issues) > 0 {
		t.Fatal(issues)
	}
	for _, dir := range []string{claude, codex} {
		if raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md")); err != nil || !strings.Contains(string(raw), "selected") || !isLink(dir) {
			t.Fatalf("%s not linked to selected copy: %s %v", dir, raw, err)
		}
	}
}

func TestInstallConflictAgainstUnmanagedSkill(t *testing.T) {
	for _, action := range []string{"keep", "replace", "delete"} {
		t.Run(action, func(t *testing.T) {
			svc, home := conflictService(t)
			at := filepath.Join(home, ".claude", "skills", "review")
			source := filepath.Join(home, "source")
			writeBatchSkill(t, at, "review", "unmanaged")
			writeBatchSkill(t, source, "review", "incoming")
			scan := callOK(t, svc, "scan_skills", map[string]any{"source": source})
			c := conflictFor(t, scan, "claude")
			params := map[string]any{"token": scan["token"], "paths": []string{""}, "agents": []string{"claude", "codex"}}
			callErr(t, svc, "install_skills", params)
			c["action"] = action
			params["resolutions"] = []any{c}
			res := callOK(t, svc, "install_skills", params)
			if issues := res["report"].(map[string]any)["issues"].([]any); len(issues) > 0 {
				t.Fatal(issues)
			}
			callOK(t, svc, "sync", nil)
			got, err := os.ReadFile(filepath.Join(at, "SKILL.md"))
			switch action {
			case "keep":
				if isLink(at) || !strings.Contains(string(got), "unmanaged") {
					t.Fatal("changed the existing skill")
				}
			case "replace":
				if !isLink(at) || !strings.Contains(string(got), "incoming") {
					t.Fatal("did not replace skill")
				}
			case "delete":
				if !os.IsNotExist(err) {
					t.Fatal("local copy was not removed or was reassigned")
				}
			}
			if !isFile(filepath.Join(source, "SKILL.md")) || !isLink(filepath.Join(home, ".codex", "skills", "review")) {
				t.Fatal("source or other Agent affected")
			}
		})
	}
}

func TestInstallConflictCannotDeleteSource(t *testing.T) {
	svc, home := conflictService(t)
	at := filepath.Join(home, ".claude", "skills", "review")
	writeBatchSkill(t, at, "review", "original")
	scan := callOK(t, svc, "scan_skills", map[string]any{"source": at})
	c := conflictFor(t, scan, "claude")
	c["action"] = "delete"
	callErr(t, svc, "install_skills", map[string]any{"token": scan["token"], "paths": []string{""}, "agents": []string{"claude"}, "resolutions": []any{c}})
	if !isFile(filepath.Join(at, "SKILL.md")) {
		t.Fatal("source removed")
	}
}
