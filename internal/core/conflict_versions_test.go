package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConflictSkillVersions(t *testing.T) {
	svc, home := conflictService(t)
	seedManagedReview(t, svc, "skills", home, []string{}...)
	library := filepath.Join(home, ".siu", "skills", "review", "SKILL.md")
	local := filepath.Join(home, ".claude", "skills", "review", "SKILL.md")
	writeSkillVersionFile(t, library, "---\nname: review\nversion: v1.9.0\n---\nLibrary")
	writeSkillVersionFile(t, local, "---\nname: review\nmetadata:\n  version: '1.10.0'\n---\n"+strings.Repeat("x", 70000))
	read := func() map[string]any {
		return conflictFor(t, callOK(t, svc, "snapshot", nil), "claude")
	}
	c := read()
	if c["localVersion"] != "1.10.0" || c["libraryVersion"] != "v1.9.0" || c["latestCandidate"] != "claude" {
		t.Fatalf("wrong Skill comparison: %v", c)
	}
	writeSkillVersionFile(t, library, "---\nname: review\nversion: 2.0.0\n---\nUpdated")
	if updated := read(); updated["latestCandidate"] != "library" || updated["groupDigest"] == c["groupDigest"] {
		t.Fatalf("did not refresh the managed version: %v", updated)
	}
	writeSkillVersionFile(t, local, "---\nname: review\nversion: 2.0.0\n---\nDifferent content")
	if equal := read(); equal["latestCandidate"] != nil || equal["localSummary"] == equal["librarySummary"] {
		t.Fatalf("same version with different revisions: %v", equal)
	}
	writeSkillVersionFile(t, local, "---\nname: review\n---\nUnversioned")
	stamp := time.Date(2030, time.April, 12, 17, 25, 0, 0, time.Local)
	if err := os.Chtimes(local, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	c = read()
	if c["latestCandidate"] != nil || c["localVersion"] != nil || !strings.Contains(c["localSummary"].(string), "SKILL.md 修改于 2030-04-12 17:25 · 修订 ") {
		t.Fatalf("mtime is informational only: %v", c)
	}
}

func TestConflictMCPVersions(t *testing.T) {
	svc, home := conflictService(t)
	callOK(t, svc, "save_server", map[string]any{
		"server": map[string]any{"name": "review", "command": "npx", "args": []string{"-y", "@sample/review@2.0.0-rc.1"}},
		"agents": []string{},
	})
	for _, tc := range []struct{ spec, version, latest string }{
		{"@sample/review@2.0.0", "2.0.0", "claude"},
		{"@sample/review@1.10.0", "1.10.0", "library"},
		{"another@3.1.1", "3.1.1", ""},
		{"@sample/review@latest", "", ""},
		{"@sample/review@1.2.3-dummy-secret", "", ""},
	} {
		writeBackupConflictFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"review":{"command":"npx","args":["`+tc.spec+`","--token","dummy-secret"]}}}`)
		c := conflictFor(t, callOK(t, svc, "snapshot", nil), "claude")
		version, _ := c["localVersion"].(string)
		latest, _ := c["latestCandidate"].(string)
		raw, err := json.Marshal(c)
		if err != nil || version != tc.version || latest != tc.latest || c["libraryVersion"] != "2.0.0-rc.1" || strings.Contains(string(raw), "dummy-secret") || strings.Contains(string(raw), "@sample") {
			t.Fatalf("%s: unsafe or wrong version details: %s %v", tc.spec, raw, err)
		}
	}
}

func TestConflictPackageVersions(t *testing.T) {
	for _, tc := range []struct{ command, args, want string }{
		{"uvx", "--from review==1.21.3 review", "1.21.3"},
		{"uvx", "review@0.5.1", "0.5.1"},
		{"docker", "run --rm registry.example:5000/agent/review:v1.2.3", "v1.2.3"},
		{"docker", "run registry.example:5000/agent/review", ""},
		{"docker", "run review@sha256:1234", ""},
		{"npx", "-y review --key 2.3.4", ""},
		{"npx", "review@^1.2.3", ""},
		{"node", "app.js --version 5.0.0", ""},
	} {
		if v := mcpConflictVersion(Server{Command: tc.command, Args: strings.Fields(tc.args)}); v.number != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.command, tc.args, v.number, tc.want)
		}
	}
}

func TestConflictPythonVersionOrder(t *testing.T) {
	for _, tc := range []struct{ left, right, want string }{
		{"1.0.0-post1", "1.0.0", ""},
		{"1.0.0-rc10", "1.0.0-rc2", ""},
		{"1.9.0", "1.10.0", "b"},
	} {
		uvx := func(number string) conflictVersion {
			v := mcpConflictVersion(Server{Command: "uvx", Args: []string{"--from", "review==" + number, "review"}})
			if v.number != number {
				t.Fatalf("missing displayed version %s", number)
			}
			return v
		}
		got := latestConflictVersion(map[string]conflictVersion{"a": uvx(tc.left), "b": uvx(tc.right)})
		if got != tc.want {
			t.Errorf("PyPI %s vs %s: latest %q, want %q", tc.left, tc.right, got, tc.want)
		}
	}
}

func TestLatestConflictVersion(t *testing.T) {
	for _, tc := range []struct{ a, b, c, want string }{
		{"1.9", "1.10", "1.9.0", "b"},
		{"1.0.0-rc.2", "1.0.0-rc.10", "1.0.0-beta", "b"},
		{"1.10.0", "1.10.0+build.7", "1.0.0", ""},
		{"release-4", "2.0.0", "1.5", ""},
		{"1.0.0", "2.0.0", "", ""},
	} {
		versions := map[string]conflictVersion{"a": {"review", tc.a}, "b": {"review", tc.b}, "c": {"review", tc.c}}
		if got := latestConflictVersion(versions); got != tc.want {
			t.Errorf("%+v: got %q", tc, got)
		}
	}
}
