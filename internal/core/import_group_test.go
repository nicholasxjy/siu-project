package core

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func importChoice(t *testing.T, svc *Service, kind, keep string) map[string]any {
	t.Helper()
	snap := callOK(t, svc, "snapshot", nil)
	var digest string
	for _, item := range snap["conflicts"].([]any) {
		c := item.(map[string]any)
		if c["kind"] != kind || c["name"] != "review" {
			continue
		}
		if digest != "" && digest != c["groupDigest"] {
			t.Fatal("inconsistent group digest")
		}
		digest = c["groupDigest"].(string)
	}
	if digest == "" {
		t.Fatal("missing group digest")
	}
	return map[string]any{"kind": kind, "name": "review", "keep": keep, "groupDigest": digest}
}

func seedManagedReview(t *testing.T, svc *Service, kind, home string, agents ...string) {
	t.Helper()
	if kind == "skills" {
		installBatchSkill(t, svc, home, "review", agents...)
		return
	}
	callOK(t, svc, "save_server", map[string]any{
		"server": map[string]any{"name": "review", "command": "library", "env": map[string]string{"TOKEN": "dummy-value"}},
		"agents": agents,
	})
}

func TestImportGroupSingleChoice(t *testing.T) {
	for _, kind := range []string{"mcp", "skills"} {
		for _, tc := range []struct {
			name, keep      string
			managed, paused bool
		}{
			{"new", "codex", false, false},
			{"keep-library", "library", true, false},
			{"replace", "claude", true, false},
			{"paused", "codex", true, true},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				svc, home := conflictService(t)
				if tc.managed {
					seedManagedReview(t, svc, kind, home, []string{}...)
				}
				if tc.paused {
					callOK(t, svc, "set_enabled", map[string]any{"kind": kind, "name": "review", "enabled": false})
				}
				store, err := OpenStore(EnvRooted(home), filepath.Join(home, ".siu"))
				if err != nil {
					t.Fatal(err)
				}
				ids := []string{"claude", "codex", "cursor"}
				for _, id := range ids {
					a := store.Agent(id)
					if err := os.MkdirAll(a.Home, 0o700); err != nil {
						t.Fatal(err)
					}
					if kind == "mcp" {
						if _, err := WriteMCP(a.MCP, []*Server{{Name: "review", Command: id, Args: []string{"dummy-" + id}}, {Name: "other", Command: "stay"}}, nil); err != nil {
							t.Fatal(err)
						}
					} else {
						dir := filepath.Join(a.Skills, "review")
						writeBatchSkill(t, dir, "original-name", id)
						writeBackupConflictFile(t, filepath.Join(dir, "assets", "data"), id)
						writeBatchSkill(t, filepath.Join(a.Skills, "unrelated-"+id), "other", "stay")
					}
				}
				res := callOK(t, svc, "import", importChoice(t, svc, kind, tc.keep))
				if issues := res["report"].(map[string]any)["issues"].([]any); len(issues) != 0 {
					t.Fatal(issues)
				}
				for _, stage := range []string{"result", "sync", "restart"} {
					snap := res["snapshot"].(map[string]any)
					switch stage {
					case "sync":
						snap = callOK(t, svc, "sync", nil)["snapshot"].(map[string]any)
					case "restart":
						if err := svc.Close(); err != nil {
							t.Fatal(err)
						}
						restarted := NewService("test")
						defer restarted.Close()
						snap = callOK(t, restarted, "snapshot", nil)
					}
					remaining, _ := snap["conflicts"].([]any)
					if len(snap[kind].([]any)) != 1 || (kind == "mcp" && len(remaining) != len(ids)) || (kind == "skills" && len(remaining) != 0) {
						t.Fatalf("%s: unexpected remaining conflicts %v", stage, remaining)
					}
					for _, item := range remaining {
						if item.(map[string]any)["name"] != "other" {
							t.Fatalf("%s: resolved conflict returned: %v", stage, item)
						}
					}
					entry := snap[kind].([]any)[0].(map[string]any)
					var want []any
					if tc.keep != "library" {
						want = []any{tc.keep}
					}
					if !slices.Equal(entry["agents"].([]any), want) || entry["enabled"] == tc.paused {
						t.Fatalf("%s: wrong assignments: %v", stage, entry)
					}
					if kind == "mcp" {
						if entry["command"] != tc.keep {
							t.Fatalf("%s: wrong server: %v", stage, entry)
						}
					} else if tc.keep != "library" {
						asset, err := os.ReadFile(filepath.Join(store.SkillDir("review"), "assets", "data"))
						if err != nil || string(asset) != tc.keep || entry["source"] != nil {
							t.Fatalf("%s: wrong payload %q %v", stage, asset, err)
						}
					} else if entry["source"] == nil {
						t.Fatal("lost managed source")
					}
					for _, id := range ids {
						a := store.Agent(id)
						on := !tc.paused && id == tc.keep
						if kind == "mcp" {
							servers, err := ReadMCP(a.MCP)
							server, found := servers["review"]
							if err != nil || found != on || (on && server.Command != id) || servers["other"].Command != "stay" {
								t.Fatalf("%s: %s: %v %v", stage, id, servers, err)
							}
						} else {
							path := filepath.Join(a.Skills, "review")
							_, err := os.Lstat(path)
							if (on && !LinksTo(path, store.SkillDir("review"))) || (!on && !os.IsNotExist(err)) || !isFile(filepath.Join(a.Skills, "unrelated-"+id, "SKILL.md")) {
								t.Fatalf("%s: unexpected skill on %s", stage, id)
							}
						}
					}
				}
				files := snapshotBackupConflictTree(t, filepath.Join(store.Root, "backups"))
				if tc.managed && tc.keep != "library" {
					found := false
					for path, file := range files {
						if kind == "skills" && strings.Contains(file.data, "version one") {
							found = true
						}
						if filepath.Base(path) == "server.json" {
							var old McpEntry
							found = json.Unmarshal([]byte(file.data), &old) == nil && old.Server.Command == "library" && old.Server.Env["TOKEN"] == "dummy-value"
						}
					}
					if !found {
						t.Fatal("missing previous managed payload backup")
					}
				}
			})
		}
	}
}

func TestImportGroupRequiresManualUnassignment(t *testing.T) {
	for _, kind := range []string{"mcp", "skills"} {
		t.Run(kind, func(t *testing.T) {
			svc, home := conflictService(t)
			seedManagedReview(t, svc, kind, home, "claude")
			if kind == "mcp" {
				writeBackupConflictFile(t, filepath.Join(home, ".codex", "config.toml"), "[mcp_servers.review]\ncommand = 'codex'\n")
			} else {
				writeBatchSkill(t, filepath.Join(home, ".codex", "skills", "review"), "review", "codex")
			}
			choice := importChoice(t, svc, kind, "codex")
			before := snapshotBackupConflictTree(t, home)
			if msg := callErr(t, svc, "import", choice); !strings.Contains(msg, "claude") {
				t.Fatal(msg)
			}
			if !maps.Equal(before, snapshotBackupConflictTree(t, home)) {
				t.Fatal("blocked choice modified files")
			}
			callOK(t, svc, "set_agents", map[string]any{"kind": kind, "name": "review", "agents": []string{}})
			callErr(t, svc, "import", choice)
			res := callOK(t, svc, "import", importChoice(t, svc, kind, "codex"))
			if res["snapshot"].(map[string]any)["conflicts"] != nil {
				t.Fatal("conflict after manual unassignment")
			}
		})
	}
}

func TestImportGroupStaleIsReadOnly(t *testing.T) {
	for _, change := range []string{"selected", "other", "new", "managed", "invalid-choice", "skill-asset"} {
		t.Run(change, func(t *testing.T) {
			svc, home := conflictService(t)
			kind := "mcp"
			if change == "skill-asset" {
				kind = "skills"
			}
			seedManagedReview(t, svc, kind, home, []string{}...)
			writeBackupConflictFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"review":{"command":"one"}}}`)
			writeBackupConflictFile(t, filepath.Join(home, ".codex", "config.toml"), "[mcp_servers.review]\ncommand = 'two'\n")
			writeBatchSkill(t, filepath.Join(home, ".claude", "skills", "review"), "review", "one")
			choice := importChoice(t, svc, kind, "claude")
			switch change {
			case "selected":
				writeBackupConflictFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"review":{"command":"one","custom":"changed"}}}`)
			case "other":
				writeBackupConflictFile(t, filepath.Join(home, ".codex", "config.toml"), "")
			case "new":
				writeBackupConflictFile(t, filepath.Join(home, ".cursor", "mcp.json"), `{"mcpServers":{"review":{"command":"three"}}}`)
			case "managed":
				_, store, err := openResolvedStore()
				if err != nil {
					t.Fatal(err)
				}
				store.Server("review").Server.Env["TOKEN"] = "updated-dummy"
				if err := store.Save(); err != nil {
					t.Fatal(err)
				}
			case "invalid-choice":
				choice["keep"] = "unknown"
			case "skill-asset":
				writeBackupConflictFile(t, filepath.Join(home, ".siu", "skills", "review", "asset.txt"), "changed")
			}
			before := snapshotBackupConflictTree(t, home)
			callErr(t, svc, "import", choice)
			if !maps.Equal(before, snapshotBackupConflictTree(t, home)) {
				t.Fatal("stale group modified files")
			}
			if change == "skill-asset" {
				fresh := importChoice(t, svc, kind, "claude")
				if fresh["groupDigest"] == choice["groupDigest"] {
					t.Fatal("refreshed group still describes the old managed content")
				}
				callOK(t, svc, "import", fresh)
			}
		})
	}
}

func TestImportGroupRedactedDifferences(t *testing.T) {
	svc, home := conflictService(t)
	callOK(t, svc, "save_server", map[string]any{
		"server": map[string]any{"name": "review", "transport": "http", "url": "https://example.com/dummy-library?api_key=dummy-query", "headers": map[string]string{"Authorization": "dummy-auth"}},
		"agents": []string{},
	})
	writeBackupConflictFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"review":{"type":"http","url":"https://dummy-user:dummy-password@example.com/dummy-local?session=dummy-id","headers":{"Authorization":"dummy-header"}}}}`)
	c := conflictFor(t, callOK(t, svc, "snapshot", nil), "claude")
	raw, err := json.Marshal(c)
	if err != nil || strings.Contains(string(raw), "dummy-") || !strings.Contains(c["localSummary"].(string), "地址、请求头与资源库不同") || c["librarySummary"] != "HTTP · https://example.com" {
		t.Fatalf("unsafe or missing comparison: %s %v", raw, err)
	}
}

func TestImportGroupManagedBackupFailureIsReadOnly(t *testing.T) {
	for _, kind := range []string{"mcp", "skills"} {
		t.Run(kind, func(t *testing.T) {
			svc, home := conflictService(t)
			seedManagedReview(t, svc, kind, home, []string{}...)
			if kind == "mcp" {
				writeBackupConflictFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"review":{"command":"local"}}}`)
				writeBackupConflictFile(t, filepath.Join(home, ".siu", "backups", "conflicts", "library"), "block")
			} else {
				writeBatchSkill(t, filepath.Join(home, ".claude", "skills", "review"), "review", "local")
				writeBackupConflictFile(t, filepath.Join(home, ".siu", "backups", "skills", "managed"), "block")
			}
			choice := importChoice(t, svc, kind, "claude")
			before := snapshotBackupConflictTree(t, home)
			callErr(t, svc, "import", choice)
			if !maps.Equal(before, snapshotBackupConflictTree(t, home)) {
				t.Fatal("failed managed backup modified files")
			}
		})
	}
}

func TestImportGroupLinkedSkillCopy(t *testing.T) {
	for _, keep := range []string{"claude", "codex"} {
		t.Run(keep, func(t *testing.T) {
			svc, home := conflictService(t)
			dir := filepath.Join(home, ".claude", "skills", "review")
			link := filepath.Join(home, ".codex", "skills", "review")
			writeBatchSkill(t, dir, "review", "payload")
			if err := Link(dir, link); err != nil {
				t.Fatal(err)
			}
			res := callOK(t, svc, "import", importChoice(t, svc, "skills", keep))
			if issues := res["report"].(map[string]any)["issues"].([]any); len(issues) != 0 {
				t.Fatal(issues)
			}
			for _, id := range []string{"claude", "codex"} {
				at := filepath.Join(home, "."+id, "skills", "review")
				if id == keep {
					if !LinksTo(at, filepath.Join(home, ".siu", "skills", "review")) {
						t.Fatal("source no longer usable")
					}
				} else if _, err := os.Lstat(at); !os.IsNotExist(err) {
					t.Fatalf("discarded copy still exists on %s", id)
				}
			}
		})
	}
}

func TestImportGroupLinkedSkillChain(t *testing.T) {
	svc, home := conflictService(t)
	source := filepath.Join(home, "source")
	hop := filepath.Join(home, "hop")
	claude := filepath.Join(home, ".claude", "skills", "review")
	codex := filepath.Join(home, ".codex", "skills", "review")
	writeBatchSkill(t, source, "review", "original payload")
	for _, pair := range [][2]string{{source, hop}, {hop, claude}, {claude, codex}} {
		if err := Link(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	before := readSkillVersionFile(t, filepath.Join(source, "SKILL.md"))
	result := callOK(t, svc, "import", importChoice(t, svc, "skills", "claude"))
	for _, stage := range []string{"import", "sync"} {
		if stage == "sync" {
			result = callOK(t, svc, "sync", nil)
		}
		if issues := result["report"].(map[string]any)["issues"].([]any); len(issues) > 0 {
			t.Errorf("%s: %v", stage, issues)
		}
		if _, err := os.Lstat(codex); !os.IsNotExist(err) {
			t.Errorf("%s: dependent Codex link still exists: %v", stage, err)
		}
		if !LinksTo(claude, filepath.Join(home, ".siu", "skills", "review")) ||
			readSkillVersionFile(t, filepath.Join(claude, "SKILL.md")) != before {
			t.Fatalf("%s: Claude did not adopt the original payload", stage)
		}
		if !LinksTo(hop, source) || readSkillVersionFile(t, filepath.Join(source, "SKILL.md")) != before {
			t.Fatalf("%s: external source or intermediate link changed", stage)
		}
	}
}

func TestOrderSkillLinksRelativeTarget(t *testing.T) {
	home := t.TempDir()
	store, err := OpenStore(EnvRooted(home), filepath.Join(home, ".siu"))
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(home, "external", "skills")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Link(parent, store.Agent("codex").Skills); err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(store.Agent("claude").Skills, "review")
	writeBatchSkill(t, claude, "review", "payload")
	if err := Link(claude, filepath.Join(home, "external", "hop")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "hop"), filepath.Join(parent, "review")); err != nil {
		t.Skipf("relative symlinks unavailable: %v", err)
	}
	actions := []ConflictResolution{
		{ResourceConflict: ResourceConflict{Agent: "claude", Name: "review"}},
		{ResourceConflict: ResourceConflict{Agent: "codex", Name: "review"}},
	}
	if err := orderSkillLinks(store, actions); err != nil || actions[0].Agent != "codex" {
		t.Fatalf("expected Codex before Claude: %v, %v", actions, err)
	}
}

func TestOrderSkillLinksRejectsCycle(t *testing.T) {
	home := t.TempDir()
	store, err := OpenStore(EnvRooted(home), filepath.Join(home, ".siu"))
	if err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(store.Agent("claude").Skills, "review")
	hop := filepath.Join(home, "hop")
	if err := Link(hop, claude); err != nil {
		t.Fatal(err)
	}
	if err := Link(claude, hop); err != nil {
		t.Fatal(err)
	}
	actions := []ConflictResolution{{
		ResourceConflict: ResourceConflict{Agent: "claude", Kind: "skills", Name: "review"},
		Action:           "replace",
	}}
	if err := orderSkillLinks(store, actions); err == nil || !strings.Contains(err.Error(), "循环") {
		t.Fatalf("expected a link cycle error, got %v", err)
	}
}

func TestImportGroupSharedMCPFile(t *testing.T) {
	svc, home := conflictService(t)
	primary := filepath.Join(home, ".claude.json")
	writeBackupConflictFile(t, primary, `{"mcpServers":{"review":{"type":"stdio","command":"shared","args":[],"env":{}}}}`)
	if err := os.MkdirAll(filepath.Join(home, ".cursor"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(primary, filepath.Join(home, ".cursor", "mcp.json")); err != nil {
		t.Skipf("file links unavailable: %v", err)
	}
	params := importChoice(t, svc, "mcp", "claude")
	before := snapshotBackupConflictTree(t, home)
	if result := callService(t, svc, "import", params); result["ok"] == true {
		raw, _ := os.ReadFile(primary)
		t.Fatalf("shared file was processed: %s", raw)
	}
	if !maps.Equal(before, snapshotBackupConflictTree(t, home)) {
		t.Fatal("overlapping choice modified files")
	}
}

func TestImportGroupFailedCleanupRemainsVisible(t *testing.T) {
	svc, home := conflictService(t)
	seedManagedReview(t, svc, "mcp", home, "codex")
	local := filepath.Join(home, ".claude.json")
	const original = `{"mcpServers":{"review":{"command":"local"}}}`
	writeBackupConflictFile(t, local, original)
	writeBackupConflictFile(t, filepath.Join(home, ".siu", "backups", "conflicts", "claude"), "blocks private backup")
	res := callOK(t, svc, "import", importChoice(t, svc, "mcp", "library"))
	if issues := res["report"].(map[string]any)["issues"].([]any); len(issues) == 0 {
		t.Fatal("missing failure report")
	}
	conflictFor(t, res["snapshot"].(map[string]any), "claude")
	callOK(t, svc, "sync", nil)
	conflictFor(t, callOK(t, svc, "snapshot", nil), "claude")
	if data, err := os.ReadFile(local); err != nil || string(data) != original {
		t.Fatalf("unbacked copy changed: %q %v", data, err)
	}
}
