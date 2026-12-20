package core

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func requireImportRefused(t *testing.T, svc *Service, home, kind, keep, reason string) {
	t.Helper()
	choice := importChoice(t, svc, kind, keep)
	before := snapshotBackupConflictTree(t, home)
	result := callService(t, svc, "import", choice)
	message, _ := result["error"].(string)
	if result["ok"] == true || !strings.Contains(message, reason) || strings.Contains(message, "DUMMY_TOKEN") {
		t.Errorf("expected refusal mentioning %q, got ok=%v error=%q", reason, result["ok"], message)
	}
	if !maps.Equal(before, snapshotBackupConflictTree(t, home)) {
		t.Error("refused import changed the library, backups or Agent files")
	}
}

func requireCaseAlias(t *testing.T, original, alias string) {
	t.Helper()
	info, err := os.Stat(original)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.Stat(alias)
	if os.IsNotExist(err) {
		t.Skip("case-sensitive filesystem")
	}
	if err != nil || !os.SameFile(info, other) {
		t.Fatalf("not an alias: %s, %v", alias, err)
	}
}

func TestImportGroupDestinationIdentity(t *testing.T) {
	for _, alias := range []string{"case", "hardlink"} {
		t.Run("mcp/"+alias, func(t *testing.T) {
			svc, home := conflictService(t)
			primary := filepath.Join(home, ".claude.json")
			other := filepath.Join(home, ".cursor", "mcp.json")
			writeBackupConflictFile(t, primary, `{"mcpServers":{"review":{"type":"stdio","command":"shared","args":[],"env":{}}}}`)
			if err := os.MkdirAll(filepath.Dir(other), 0o700); err != nil {
				t.Fatal(err)
			}
			if alias == "case" {
				upper := filepath.Join(home, ".CLAUDE.json")
				requireCaseAlias(t, primary, upper)
				if err := os.Symlink(upper, other); err != nil {
					t.Skipf("file symlinks unavailable: %v", err)
				}
			} else if err := os.Link(primary, other); err != nil {
				t.Skipf("hard links unavailable: %v", err)
			}
			requireImportRefused(t, svc, home, "mcp", "claude", "共用")
		})
	}
	for _, alias := range []string{"same", "case"} {
		t.Run("skills/"+alias, func(t *testing.T) {
			svc, home := conflictService(t)
			dir := filepath.Join(home, ".claude", "skills")
			writeBatchSkill(t, filepath.Join(dir, "review"), "review", "shared")
			if alias == "case" {
				upper := filepath.Join(home, ".CLAUDE", "skills")
				requireCaseAlias(t, dir, upper)
				dir = upper
			}
			if err := Link(dir, filepath.Join(home, ".codex", "skills")); err != nil {
				t.Fatal(err)
			}
			requireImportRefused(t, svc, home, "skills", "claude", "共用")
		})
	}
}

func TestImportGroupReleaseDeletedSkill(t *testing.T) {
	for _, scenario := range []string{"library", "local", "partial"} {
		t.Run(scenario, func(t *testing.T) {
			svc, home := conflictService(t)
			seedManagedReview(t, svc, "mcp", home, "claude")
			installBatchSkill(t, svc, home, "other", "claude")
			assigned := []string{"claude"}
			if scenario == "partial" {
				assigned = append(assigned, "codex")
			}
			seedManagedReview(t, svc, "skills", home, assigned...)
			for _, id := range assigned {
				path := filepath.Join(home, "."+id, "skills", "review")
				if err := Unlink(path); err != nil {
					t.Fatal(err)
				}
				writeBatchSkill(t, path, "review", "unmanaged "+id)
			}
			keep := "library"
			if scenario == "local" {
				keep = "codex"
				writeBatchSkill(t, filepath.Join(home, ".codex", "skills", "review"), "review", "chosen")
			}
			if scenario == "partial" {
				writeBackupConflictFile(t, filepath.Join(home, ".siu", "backups", "conflicts", "codex"), "blocked")
			}
			res := callOK(t, svc, "import", importChoice(t, svc, "skills", keep))
			issues := res["report"].(map[string]any)["issues"].([]any)
			if (len(issues) > 0) != (scenario == "partial") {
				t.Fatalf("unexpected issues: %v", issues)
			}
			_, saved, err := openResolvedStore()
			if err != nil {
				t.Fatal(err)
			}
			ap := saved.Lib.Applied["claude"]
			if ap.Skills.Has("review") || !ap.Skills.Has("other") || !ap.MCP.Has("review") {
				t.Errorf("unexpected persisted Claude ownership: %+v", ap)
			}
			if scenario != "library" && !saved.Lib.Applied["codex"].Skills.Has("review") {
				t.Error("cleared ownership of a failed or newly adopted item")
			}
			if scenario == "partial" {
				conflictFor(t, res["snapshot"].(map[string]any), "codex")
			}
			external := filepath.Join(home, "external")
			writeBatchSkill(t, external, "review", "new external payload")
			link := filepath.Join(home, ".claude", "skills", "review")
			if err := Link(external, link); err != nil {
				t.Fatal(err)
			}
			snap := callOK(t, svc, "snapshot", nil)
			res = callOK(t, svc, "set_agents", map[string]any{"kind": "skills", "name": "review", "agents": []string{"claude"}})
			if !LinksTo(link, external) || len(res["report"].(map[string]any)["issues"].([]any)) == 0 {
				t.Error("set_agents did not protect the new link")
			}
			if snap["conflicts"] == nil {
				t.Fatal("new link missing from snapshot")
			}
			conflictFor(t, snap, "claude")
		})
	}
}

func TestImportGroupRejectLossyMCP(t *testing.T) {
	for _, tc := range []struct {
		name, agent, path, config string
		paused                    bool
	}{
		{"restricted tools", "copilot", ".copilot/mcp-config.json", `{"mcpServers":{"review":{"type":"local","command":"review","tools":["read"]}}}`, false},
		{"implicit tools", "copilot", ".copilot/mcp-config.json", `{"mcpServers":{"review":{"type":"local","command":"review"}}}`, false},
		{"tool filter", "codex", ".codex/config.toml", "[mcp_servers.review]\ncommand='review'\nenabled_tools=['read']\n", false},
		{"paused credentials", "codex", ".codex/config.toml", "[mcp_servers.review]\nurl='https://example.test'\nbearer_token_env_var='DUMMY_TOKEN'\nenabled_tools=['read']\n", true},
		{"active credentials", "codex", ".codex/config.toml", "[mcp_servers.review]\nurl='https://example.test'\nbearer_token_env_var='DUMMY_TOKEN'\n", false},
		{"invalid argument", "claude", ".claude.json", `{"mcpServers":{"review":{"command":"review","args":["--restrict",1]}}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, home := conflictService(t)
			seedManagedReview(t, svc, "mcp", home, []string{}...)
			if tc.paused {
				callOK(t, svc, "set_enabled", map[string]any{"kind": "mcp", "name": "review", "enabled": false})
			}
			writeBackupConflictFile(t, filepath.Join(home, tc.path), tc.config)
			writeBackupConflictFile(t, filepath.Join(home, ".cursor", "mcp.json"), `{"mcpServers":{"review":{"command":"other"}}}`)
			requireImportRefused(t, svc, home, "mcp", tc.agent, "无损")
			callOK(t, svc, "sync", nil)
			if data, err := os.ReadFile(filepath.Join(home, tc.path)); err != nil || string(data) != tc.config {
				t.Fatalf("sync changed the refused source: %v", err)
			}
		})
	}
}

func TestImportGroupExplicitCopilotTools(t *testing.T) {
	svc, home := conflictService(t)
	seedManagedReview(t, svc, "mcp", home, []string{}...)
	path := filepath.Join(home, ".copilot", "mcp-config.json")
	writeBackupConflictFile(t, path, `{"mcpServers":{"review":{"type":"local","command":"review","tools":["*"]}}}`)
	callOK(t, svc, "import", importChoice(t, svc, "mcp", "copilot"))
	callOK(t, svc, "sync", nil)
	entries, err := readRawMCP(&McpFile{Path: path, Format: FormatCopilot})
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected a single Copilot server: %v", err)
	}
	tools, ok := entries[0].value.(*OrderedObject).Get("tools")
	if !ok || !orderedEqual(tools, []any{"*"}) {
		t.Fatal("explicit Copilot tool permissions changed")
	}
}

func TestImportGroupLosslessMCPAfterResume(t *testing.T) {
	svc, home := conflictService(t)
	seedManagedReview(t, svc, "mcp", home, []string{}...)
	params := map[string]any{"kind": "mcp", "name": "review", "enabled": false}
	callOK(t, svc, "set_enabled", params)
	path := filepath.Join(home, ".codex", "config.toml")
	writeBackupConflictFile(t, path, "[mcp_servers.review]\nurl='https://example.test'\nhttp_headers={Authorization='dummy-header'}\n")
	callOK(t, svc, "import", importChoice(t, svc, "mcp", "codex"))
	params["enabled"] = true
	callOK(t, svc, "set_enabled", params)
	callOK(t, svc, "sync", nil)
	entries, err := ReadMCP(&McpFile{Path: path, Format: FormatCodex})
	if err != nil || entries["review"].Headers["Authorization"] != "dummy-header" {
		t.Fatal("supported header lost after resuming and syncing", err)
	}
}

func TestImportGroupCopyableSkillFileLink(t *testing.T) {
	svc, home := conflictService(t)
	source := filepath.Join(home, ".claude", "skills", "review")
	writeBatchSkill(t, source, "review", "source")
	file := filepath.Join(home, "guide.txt")
	writeBackupConflictFile(t, file, "guide")
	if err := os.Symlink(file, filepath.Join(source, "guide.txt")); err != nil {
		t.Skipf("file symlinks unavailable: %v", err)
	}
	other := filepath.Join(home, ".codex", "skills", "review")
	writeBatchSkill(t, other, "review", "other")
	if err := Link(source, filepath.Join(other, "scripts")); err != nil {
		t.Fatal(err)
	}
	res := callOK(t, svc, "import", importChoice(t, svc, "skills", "claude"))
	if issues := res["report"].(map[string]any)["issues"].([]any); len(issues) > 0 {
		t.Fatal(issues)
	}
	dest := filepath.Join(home, ".siu", "skills", "review", "guide.txt")
	if data, err := os.ReadFile(dest); err != nil || string(data) != "guide" || isLink(dest) {
		t.Fatalf("regular file link did not copy its payload: %v", err)
	}
}

func TestImportGroupRejectsChangedLinkedSkill(t *testing.T) {
	svc, home := conflictService(t)
	source := filepath.Join(home, "source")
	writeBatchSkill(t, source, "review", "original")
	writeBatchSkill(t, filepath.Join(home, ".claude", "skills", "review"), "review", "other")
	if err := Link(source, filepath.Join(home, ".codex", "skills", "review")); err != nil {
		t.Fatal(err)
	}
	choice := importChoice(t, svc, "skills", "claude")
	writeBackupConflictFile(t, filepath.Join(source, "assets", "guide.txt"), "new content")
	before := snapshotBackupConflictTree(t, home)
	callErr(t, svc, "import", choice)
	if !maps.Equal(before, snapshotBackupConflictTree(t, home)) {
		t.Fatal("stale import changed the linked Skill or other files")
	}
	if fresh := importChoice(t, svc, "skills", "claude"); fresh["groupDigest"] == choice["groupDigest"] {
		t.Fatal("changes in the linked Skill were missing from the preview")
	}
}

func TestImportGroupRejectNestedSkillLink(t *testing.T) {
	for _, mode := range []string{"replace", "new"} {
		t.Run(mode, func(t *testing.T) {
			svc, home := conflictService(t)
			if mode == "replace" {
				seedManagedReview(t, svc, "skills", home, []string{}...)
			}
			dir := filepath.Join(home, ".claude", "skills", "review")
			writeBatchSkill(t, dir, "review", "run scripts/check")
			writeBatchSkill(t, filepath.Join(home, ".codex", "skills", "review"), "review", "other")
			scripts := filepath.Join(home, "tooling")
			writeBackupConflictFile(t, filepath.Join(scripts, "check"), "payload")
			if err := Link(scripts, filepath.Join(dir, "scripts")); err != nil {
				t.Fatal(err)
			}
			requireImportRefused(t, svc, home, "skills", "claude", "scripts")
		})
	}
}
