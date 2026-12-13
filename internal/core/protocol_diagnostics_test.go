package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBuildSnapshotDiagnosticsAndRedactedConflictSummary(t *testing.T) {
	home := t.TempDir()
	env := EnvRooted(home)
	root := filepath.Join(home, ".siu")

	claudeDir := filepath.Join(home, ".claude")
	codexDir := filepath.Join(home, ".codex")
	geminiDir := filepath.Join(home, ".gemini")
	for _, d := range []string{claudeDir, codexDir, geminiDir, filepath.Join(home, ".claude", "skills")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Write a conflict in Claude with secret URL credentials and header secrets,
	// plus unreadable TOML in Codex, and drift in Gemini.
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{
  "mcpServers": {
    "github": {
      "type": "http",
      "url": "https://user:supersecret@api.example.com/mcp?token=topsecret123&mode=ro",
      "headers": { "Authorization": "Bearer secret-hdr-val" }
    }
  }
}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte("[mcp_servers.broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(geminiDir, "settings.json"), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := OpenStore(env, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AddServer(Server{
		Name:      "github",
		Transport: TransportHttp,
		URL:       "https://api.githubcopilot.com/mcp/",
	}, NewStringSet("codex", "gemini"), "manual"); err != nil {
		t.Fatal(err)
	}
	// Mark gemini applied without actually writing gemini settings.json -> not_applied.
	store.Lib.Applied["gemini"] = Applied{MCP: NewStringSet("github")}
	// Orphan applied entry in gemini -> orphan diagnostic.
	store.Lib.Applied["gemini"].MCP.Add("removed-srv")
	if err := os.WriteFile(filepath.Join(geminiDir, "settings.json"), []byte(`{"mcpServers":{"removed-srv":{"command":"npx"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Paused skill with leftover symlink -> pending_removal diagnostic.
	skillDir := store.SkillDir("paused-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: paused-skill\ndescription: Paused test skill\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store.Lib.Skills = append(store.Lib.Skills, SkillEntry{
		Name:        "paused-skill",
		Description: "Paused test skill",
		Agents:      NewStringSet("claude"),
		Enabled:     false,
	})
	apClaude := store.Lib.Applied["claude"]
	apClaude.Skills = NewStringSet("paused-skill")
	store.Lib.Applied["claude"] = apClaude
	if err := Link(skillDir, filepath.Join(home, ".claude", "skills", "paused-skill")); err != nil {
		t.Fatal(err)
	}

	if err := store.Save(); err != nil {
		t.Fatal(err)
	}

	snap := BuildSnapshot(store, home, "test")

	// Conflict summary for github in claude must be present and must redact secrets.
	var githubConflict *ResourceConflict
	for i := range snap.Conflicts {
		c := &snap.Conflicts[i]
		if c.Kind == "mcp" && c.Name == "github" && c.Agent == "claude" {
			githubConflict = c
			break
		}
	}
	if githubConflict == nil {
		t.Fatalf("expected github conflict for claude, got %+v", snap.Conflicts)
	}
	if githubConflict.LocalSummary == "" {
		t.Fatal("expected non-empty LocalSummary on conflict")
	}
	for _, secret := range []string{"supersecret", "topsecret123", "secret-hdr-val"} {
		if strings.Contains(githubConflict.LocalSummary, secret) {
			t.Fatalf("LocalSummary leaked secret %q: %s", secret, githubConflict.LocalSummary)
		}
	}

	// Resolution omitting LocalSummary must still validate cleanly (backwards compatibility).
	omittedSummary := ResourceConflict{
		Kind:   githubConflict.Kind,
		Name:   githubConflict.Name,
		Agent:  githubConflict.Agent,
		Digest: githubConflict.Digest,
	}
	if err := validateResolutions([]ResourceConflict{*githubConflict}, []ConflictResolution{{
		ResourceConflict: omittedSummary,
		Action:           "keep",
	}}); err != nil {
		t.Fatalf("validateResolutions failed when localSummary omitted: %v", err)
	}

	// Verify structured diagnostics cover unreadable_config, not_applied, pending_removal, and orphan.
	hasDiag := func(kind, name, agent, code string) bool {
		return slices.ContainsFunc(snap.Diagnostics, func(d DiagnosticDTO) bool {
			return d.Kind == kind && d.Name == name && d.Agent == agent && d.Code == code && d.Message != ""
		})
	}
	if !hasDiag("mcp", "github", "codex", "unreadable_config") {
		t.Fatalf("expected codex unreadable_config diagnostic for github, got %+v", snap.Diagnostics)
	}
	if !hasDiag("mcp", "github", "gemini", "not_applied") {
		t.Fatalf("expected gemini not_applied diagnostic for github, got %+v", snap.Diagnostics)
	}
	if !hasDiag("skills", "paused-skill", "claude", "pending_removal") {
		t.Fatalf("expected claude pending_removal diagnostic for paused-skill, got %+v", snap.Diagnostics)
	}
	if !hasDiag("mcp", "removed-srv", "gemini", "orphan") {
		t.Fatalf("expected gemini orphan diagnostic for removed-srv, got %+v", snap.Diagnostics)
	}
	if !hasDiag("agent", "", "codex", "unreadable_config") {
		t.Fatalf("expected agent unreadable_config diagnostic for codex, got %+v", snap.Diagnostics)
	}
}
