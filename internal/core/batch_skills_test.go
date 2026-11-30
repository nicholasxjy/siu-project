package core

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func newBatchSkillService(t *testing.T) (*Service, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv(TestHomeVar, home)
	for _, dir := range []string{".claude", ".codex"} {
		if err := os.Mkdir(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService("")
	t.Cleanup(func() {
		if err := svc.Close(); err != nil {
			t.Error(err)
		}
	})
	return svc, home
}

func writeBatchSkill(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("---\nname: %s\ndescription: %s test skill\n---\n%s\n", name, name, body)
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func installBatchSkill(t *testing.T, svc *Service, home, name string, agents ...string) string {
	t.Helper()
	dir := filepath.Join(home, "sources", name)
	writeBatchSkill(t, dir, name, "version one")
	scan := callOK(t, svc, "scan_skills", map[string]any{"source": dir})
	callOK(t, svc, "install_skills", map[string]any{
		"token": scan["token"], "paths": []string{""}, "agents": agents,
	})
	callOK(t, svc, "release_scan", map[string]any{"token": scan["token"]})
	return dir
}

func batchSkillEntries(t *testing.T, snapshot any) map[string]map[string]any {
	t.Helper()
	snap, _ := snapshot.(map[string]any)
	rows, ok := snap["skills"].([]any)
	if !ok {
		t.Fatalf("snapshot has no skills array: %v", snapshot)
	}
	entries := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		entry := row.(map[string]any)
		entries[entry["name"].(string)] = entry
	}
	return entries
}

func callBatchSkills(t *testing.T, svc *Service, params map[string]any) (map[string]map[string]any, map[string]string, map[string]any) {
	t.Helper()
	data := callOK(t, svc, "batch_skills", params)
	items, ok := data["items"].([]any)
	if !ok {
		t.Fatalf("batch_skills data has no items array: %v", data)
	}
	statuses := make(map[string]string, len(items))
	for _, item := range items {
		row, _ := item.(map[string]any)
		name, _ := row["name"].(string)
		status, _ := row["status"].(string)
		message, hasMessage := row["message"].(string)
		if name == "" || !slices.Contains([]string{"done", "skipped", "failed"}, status) || !hasMessage {
			t.Fatalf("invalid batch item: %v", item)
		}
		if status != "done" && strings.TrimSpace(message) == "" {
			t.Fatalf("%s item %q has no explanation", status, name)
		}
		if _, duplicate := statuses[name]; duplicate {
			t.Fatalf("duplicate batch item for %q: %v", name, items)
		}
		statuses[name] = status
	}
	report, _ := data["report"].(map[string]any)
	if _, ok := report["changed"].(float64); !ok {
		t.Fatalf("report has no numeric changed field: %v", report)
	}
	if _, ok := report["issues"].([]any); !ok {
		t.Fatalf("report has no issues array: %v", report)
	}
	return batchSkillEntries(t, data["snapshot"]), statuses, report
}

func assertBatchSkillState(t *testing.T, entry map[string]any, enabled bool, agents ...any) {
	t.Helper()
	assigned, _ := entry["agents"].([]any)
	if entry["enabled"] != enabled || !slices.Equal(assigned, agents) {
		t.Fatalf("skill %v enabled/agents = %v/%v, want %v/%v", entry["name"], entry["enabled"], assigned, enabled, agents)
	}
	states, _ := entry["states"].(map[string]any)
	for _, agent := range []string{"claude", "codex"} {
		want := "off"
		if slices.Contains(agents, any(agent)) {
			want = "paused"
			if enabled {
				want = "on"
			}
		}
		if states[agent] != want {
			t.Fatalf("skill %v state for %s = %v, want %s", entry["name"], agent, states[agent], want)
		}
	}
}

func TestServiceBatchSkillsAssignmentAndPauseDeltas(t *testing.T) {
	svc, home := newBatchSkillService(t)
	installBatchSkill(t, svc, home, "active", "claude")
	installBatchSkill(t, svc, home, "paused", "codex")
	installBatchSkill(t, svc, home, "untouched", "claude")
	installBatchSkill(t, svc, home, "untouched-paused", "codex")
	for _, name := range []string{"paused", "untouched-paused"} {
		callOK(t, svc, "set_enabled", map[string]any{"kind": "skills", "name": name, "enabled": false})
	}
	initial := batchSkillEntries(t, callOK(t, svc, "snapshot", nil))

	steps := []struct {
		label         string
		action        string
		agents        []string
		activeChanged bool
		pausedChanged bool
		activeOn      bool
		pausedOn      bool
		activeAgents  []any
		pausedAgents  []any
		changed       float64
	}{
		{"assign codex", "assign", []string{"codex"}, true, false, true, false, []any{"claude", "codex"}, []any{"codex"}, 1},
		{"assign claude", "assign", []string{"claude"}, false, true, true, false, []any{"claude", "codex"}, []any{"claude", "codex"}, 0},
		{"repeat assign", "assign", []string{"claude", "codex"}, false, false, true, false, []any{"claude", "codex"}, []any{"claude", "codex"}, 0},
		{"unassign", "unassign", []string{"claude"}, true, true, true, false, []any{"codex"}, []any{"codex"}, 1},
		{"repeat unassign", "unassign", []string{"claude"}, false, false, true, false, []any{"codex"}, []any{"codex"}, 0},
		{"pause", "pause", nil, true, false, false, false, []any{"codex"}, []any{"codex"}, 1},
		{"repeat pause", "pause", nil, false, false, false, false, []any{"codex"}, []any{"codex"}, 0},
		{"resume", "resume", nil, true, true, true, true, []any{"codex"}, []any{"codex"}, 2},
		{"repeat resume", "resume", nil, false, false, true, true, []any{"codex"}, []any{"codex"}, 0},
	}
	for _, step := range steps {
		t.Run(step.label, func(t *testing.T) {
			params := map[string]any{"names": []string{"active", "paused"}, "action": step.action}
			if step.agents != nil {
				params["agents"] = step.agents
			}
			entries, statuses, report := callBatchSkills(t, svc, params)
			if len(statuses) != 2 {
				t.Errorf("statuses = %v, want results for both selected skills", statuses)
			}
			for name, changed := range map[string]bool{"active": step.activeChanged, "paused": step.pausedChanged} {
				if status := statuses[name]; status != "done" && (changed || status != "skipped") {
					t.Errorf("unexpected status for %s (desired state changed: %t): %q", name, changed, status)
				}
			}
			if report["changed"] != step.changed || len(report["issues"].([]any)) != 0 {
				t.Errorf("report = %v, want %v changes and no issues", report, step.changed)
			}
			assertBatchSkillState(t, entries["active"], step.activeOn, step.activeAgents...)
			assertBatchSkillState(t, entries["paused"], step.pausedOn, step.pausedAgents...)
			for _, name := range []string{"untouched", "untouched-paused"} {
				if !reflect.DeepEqual(entries[name], initial[name]) {
					t.Errorf("unselected skill %q changed: %v", name, entries[name])
				}
			}
		})
	}
}

func TestServiceBatchSkillsUpdateSelectedLocalSources(t *testing.T) {
	svc, home := newBatchSkillService(t)
	broken := installBatchSkill(t, svc, home, "broken-source", "claude")
	selected := installBatchSkill(t, svc, home, "selected-source", "codex")
	untouched := installBatchSkill(t, svc, home, "untouched-source", "claude")
	writeBatchSkill(t, filepath.Join(home, ".claude", "skills", "imported"), "imported", "version one")
	callOK(t, svc, "import", map[string]any{"kind": "skills", "name": "imported"})
	initial := batchSkillEntries(t, callOK(t, svc, "snapshot", nil))

	if err := os.Remove(filepath.Join(broken, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	writeBatchSkill(t, selected, "selected-source", "version two")
	writeBatchSkill(t, untouched, "untouched-source", "version two")
	params := map[string]any{
		"names": []string{"broken-source", "imported", "selected-source"}, "action": "update",
	}

	entries, statuses, _ := callBatchSkills(t, svc, params)
	wantStatuses := map[string]string{"broken-source": "failed", "imported": "skipped", "selected-source": "done"}
	if !maps.Equal(statuses, wantStatuses) {
		t.Errorf("statuses = %v, want %v", statuses, wantStatuses)
	}
	for _, name := range []string{"broken-source", "imported", "selected-source", "untouched-source"} {
		want := "version one"
		if name == "selected-source" {
			want = "version two"
			if entries[name]["hash"] == initial[name]["hash"] {
				t.Error("updated skill has its original hash")
			}
			assertBatchSkillState(t, entries[name], true, "codex")
		} else if !reflect.DeepEqual(entries[name], initial[name]) {
			t.Errorf("skill %q changed in snapshot: %v", name, entries[name])
		}
		content := callOK(t, svc, "skill_content", map[string]any{"name": name})
		if text, _ := content["content"].(string); !strings.HasSuffix(text, "\n"+want+"\n") {
			t.Errorf("skill %q content = %q, want body %q", name, text, want)
		}
	}

	repeated, statuses, report := callBatchSkills(t, svc, map[string]any{"names": []string{"selected-source"}, "action": "update"})
	if len(statuses) != 1 || (statuses["selected-source"] != "done" && statuses["selected-source"] != "skipped") {
		t.Errorf("up-to-date skill statuses = %v, want a successful result for selected-source", statuses)
	}
	if report["changed"] != float64(0) || !reflect.DeepEqual(repeated, entries) {
		t.Errorf("up-to-date update changed state: report = %v, skills = %v", report, repeated)
	}
}

func TestBatchUpdateByInstalledAlias(t *testing.T) {
	svc, home := newBatchSkillService(t)
	first := installBatchSkill(t, svc, home, "shared", "claude")
	second := filepath.Join(home, "second-source")
	writeBatchSkill(t, second, "shared", "another source")
	scan := callOK(t, svc, "scan_skills", map[string]any{"source": second})
	callOK(t, svc, "install_skills", map[string]any{"token": scan["token"], "paths": []string{""}, "agents": []string{"claude"}})
	writeBatchSkill(t, first, "shared", "pending update")
	writeBatchSkill(t, second, "shared", "updated alias")
	_, statuses, _ := callBatchSkills(t, svc, map[string]any{"action": "update", "names": []string{"shared-2"}})
	if !maps.Equal(statuses, map[string]string{"shared-2": "done"}) {
		t.Fatalf("unexpected update results: %v", statuses)
	}
	for name, want := range map[string]string{"shared": "version one", "shared-2": "updated alias"} {
		content := callOK(t, svc, "skill_content", map[string]any{"name": name})["content"].(string)
		if ParseSkillMeta(content).Name != name || !strings.HasSuffix(content, want+"\n") {
			t.Errorf("installed %s content = %q", name, content)
		}
	}
}

func TestServiceBatchSkillsDeletePartialResults(t *testing.T) {
	svc, home := newBatchSkillService(t)
	installBatchSkill(t, svc, home, "remove-blocked", "claude")
	installBatchSkill(t, svc, home, "remove-active", "codex")
	installBatchSkill(t, svc, home, "remove-paused", "codex")
	installBatchSkill(t, svc, home, "keep", "codex")
	callOK(t, svc, "set_enabled", map[string]any{"kind": "skills", "name": "remove-paused", "enabled": false})
	initial := batchSkillEntries(t, callOK(t, svc, "snapshot", nil))

	// Temporarily hide Claude's home so its applied link cannot be withdrawn.
	if err := os.Rename(filepath.Join(home, ".claude"), filepath.Join(home, ".claude-away")); err != nil {
		t.Fatal(err)
	}
	entries, statuses, report := callBatchSkills(t, svc, map[string]any{
		"names": []string{"remove-blocked", "remove-active", "remove-paused"}, "action": "delete",
	})
	wantStatuses := map[string]string{"remove-blocked": "failed", "remove-active": "done", "remove-paused": "done"}
	if !maps.Equal(statuses, wantStatuses) {
		t.Errorf("statuses = %v, want %v", statuses, wantStatuses)
	}
	issues, _ := report["issues"].([]any)
	if report["changed"] != float64(1) || len(issues) == 0 {
		t.Errorf("report = %v, want one link removed and an issue for the blocked deletion", report)
	}
	wantEntries := map[string]map[string]any{"keep": initial["keep"]}
	if !reflect.DeepEqual(entries, wantEntries) {
		t.Errorf("delete result skills = %v, want only unchanged keep skill", entries)
	}
	if persisted := batchSkillEntries(t, callOK(t, svc, "snapshot", nil)); !reflect.DeepEqual(persisted, wantEntries) {
		t.Errorf("persisted skills = %v, want only unchanged keep skill", persisted)
	}
	link := filepath.Join(home, ".codex", "skills", "remove-active")
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Errorf("deleted skill link at %s still exists or could not be checked: %v", link, err)
	}
	payload := filepath.Join(home, ".siu", "skills", "remove-blocked")
	if !isFile(filepath.Join(payload, "SKILL.md")) {
		t.Fatal("deleted payload must remain available until its last applied link is withdrawn")
	}
	if err := os.Rename(filepath.Join(home, ".claude-away"), filepath.Join(home, ".claude")); err != nil {
		t.Fatal(err)
	}
	retry := callOK(t, svc, "sync", nil)
	if issues := retry["report"].(map[string]any)["issues"].([]any); len(issues) > 0 {
		t.Fatalf("retry reported issues: %v", issues)
	}
	for _, path := range []string{payload, filepath.Join(home, ".claude", "skills", "remove-blocked")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("pending deletion at %s was not cleaned up: %v", path, err)
		}
	}
}

func TestBatchSkillsRetryOnlySelectedLinks(t *testing.T) {
	svc, home := newBatchSkillService(t)
	for _, name := range []string{"retry", "leave-alone"} {
		installBatchSkill(t, svc, home, name, "claude")
	}
	dir := filepath.Join(home, ".claude", "skills")
	for _, name := range []string{"retry", "leave-alone"} {
		if err := Unlink(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	_, _, report := callBatchSkills(t, svc, map[string]any{"action": "assign", "names": []string{"retry"}, "agents": []string{"claude"}})
	if report["changed"] != float64(1) || !isFile(filepath.Join(dir, "retry", "SKILL.md")) {
		t.Errorf("expected the selected assignment to be repaired, got %v", report)
	}
	if _, err := os.Lstat(filepath.Join(dir, "leave-alone")); !os.IsNotExist(err) {
		t.Errorf("unselected link should remain absent: %v", err)
	}
}

func TestServiceBatchSkillsRejectsInvalidInputWithoutMutating(t *testing.T) {
	svc, home := newBatchSkillService(t)
	installBatchSkill(t, svc, home, "selected", "claude")
	installBatchSkill(t, svc, home, "untouched", "codex")
	initial := batchSkillEntries(t, callOK(t, svc, "snapshot", nil))
	names := []string{"selected"}
	tests := []struct {
		label  string
		params map[string]any
	}{
		{"missing names", map[string]any{"action": "delete"}},
		{"empty names", map[string]any{"names": []string{}, "action": "delete"}},
		{"names not an array", map[string]any{"names": "selected", "action": "delete"}},
		{"empty name after valid name", map[string]any{"names": []string{"selected", ""}, "action": "delete"}},
		{"malformed name after valid name", map[string]any{"names": []any{"selected", 1}, "action": "delete"}},
		{"missing action", map[string]any{"names": names}},
		{"empty action", map[string]any{"names": names, "action": ""}},
		{"non-string action", map[string]any{"names": names, "action": true}},
		{"unknown action", map[string]any{"names": names, "action": "clear"}},
		{"assign without agents", map[string]any{"names": names, "action": "assign"}},
		{"assign with empty agents", map[string]any{"names": names, "action": "assign", "agents": []string{}}},
		{"unassign with empty agents", map[string]any{"names": names, "action": "unassign", "agents": []string{}}},
		{"malformed agents", map[string]any{"names": names, "action": "assign", "agents": []any{"codex", 1}}},
	}
	for _, test := range tests {
		t.Run(test.label, func(t *testing.T) {
			if msg := callErr(t, svc, "batch_skills", test.params); msg == "" || strings.Contains(msg, "unknown method") {
				t.Errorf("expected a parameter error, got %q", msg)
			}
			entries := batchSkillEntries(t, callOK(t, svc, "snapshot", nil))
			if !reflect.DeepEqual(entries, initial) {
				t.Errorf("invalid request changed skills: %v", entries)
			}
		})
	}
}
