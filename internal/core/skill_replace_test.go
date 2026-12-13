package core

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func newSkillReplaceStore(t *testing.T) (*Store, string) {
	t.Helper()
	home := t.TempDir()
	store, err := OpenStore(EnvRooted(home), filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	return store, home
}

func skillReplaceLocalSource(f FoundSkillFile) *Source {
	return &Source{Kind: "local", Dir: f.Dir}
}

func scanSkillReplaceFixture(t *testing.T, root, path, name, body string) FoundSkillFile {
	t.Helper()
	dir := filepath.Join(root, path)
	writeBatchSkill(t, dir, name, body)
	writeSkillVersionFile(t, filepath.Join(dir, "references", body+".md"), body)
	for _, f := range FindSkills(root) {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("fixture %q was not scanned under %s", path, root)
	return FoundSkillFile{}
}

func seedSkillReplaceFixture(t *testing.T, store *Store, f FoundSkillFile, name string, agents ...string) {
	t.Helper()
	names, err := store.InstallSkills([]FoundSkillFile{f}, skillReplaceLocalSource, NewStringSet(agents...))
	if err != nil || !slices.Equal(names, []string{name}) {
		t.Fatalf("seed install = %v, %v, want [%s]", names, err, name)
	}
}

func skillReplaceChoice(f FoundSkillFile, name, hash string) SkillReplacement {
	return SkillReplacement{Path: f.Path, Name: name, Hash: hash}
}

func requireSkillReplaceAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("expected %s to be absent, stat error = %v", path, err)
	}
}

func requireSkillReplaceHash(t *testing.T, dir, want string) {
	t.Helper()
	if got := HashDir(dir); got != want {
		t.Errorf("payload hash at %s = %q, want %q", dir, got, want)
	}
}

func TestInstallAndSaveSkillsDefaultAlias(t *testing.T) {
	store, home := newSkillReplaceStore(t)
	old := scanSkillReplaceFixture(t, filepath.Join(home, "old"), "", "shared-skill", "old")
	seedSkillReplaceFixture(t, store, old, "shared-skill", "claude")
	before := store.Skill("shared-skill").Clone()
	incoming := scanSkillReplaceFixture(t, filepath.Join(home, "new"), "picked", "Shared Skill", "new")
	incomingHash := HashDir(incoming.Dir)

	names, err := store.installAndSaveSkills([]FoundSkillFile{incoming}, skillReplaceLocalSource, NewStringSet("codex"), nil, nil)
	if err != nil || !slices.Equal(names, []string{"shared-skill-2"}) {
		t.Fatalf("install = %v, %v, want [shared-skill-2]", names, err)
	}
	if got := store.Skill("shared-skill"); !reflect.DeepEqual(got, &before) {
		t.Errorf("original library entry changed from %+v to %+v", before, got)
	}
	requireSkillReplaceHash(t, store.SkillDir("shared-skill"), before.Hash)
	requireSkillReplaceHash(t, incoming.Dir, incomingHash)
	alias := store.Skill("shared-skill-2")
	if alias == nil || alias.SourceName != "shared-skill" || !reflect.DeepEqual(alias.Source, skillReplaceLocalSource(incoming)) {
		t.Fatalf("alias metadata = %+v", alias)
	}
	aliasedMarkdown := readSkillVersionFile(t, filepath.Join(store.SkillDir(alias.Name), "SKILL.md"))
	if meta := ParseSkillMeta(aliasedMarkdown); meta.Name != alias.Name {
		t.Errorf("alias front matter name = %q, want %q", meta.Name, alias.Name)
	}
	persisted, err := OpenStore(EnvRooted(home), store.Root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(persisted.Lib, store.Lib) {
		t.Error("saved library differs from the in-memory library after alias installation")
	}
}

func TestInstallAndSaveSkillsExplicitReplacement(t *testing.T) {
	store, home := newSkillReplaceStore(t)
	const name = "shared-skill"
	old := scanSkillReplaceFixture(t, filepath.Join(home, "old"), "", name, "old")
	seedSkillReplaceFixture(t, store, old, name, "claude", "codex")
	// Use fixed timestamps so the test can observe both preservation and refresh.
	entry := store.Skill(name)
	entry.Enabled, entry.Installed, entry.Updated = false, 11, 12
	before := entry.Clone()
	incomingRoot := filepath.Join(home, "new")
	incoming := scanSkillReplaceFixture(t, incomingRoot, "picked", "Shared Skill", "new")
	fresh := scanSkillReplaceFixture(t, incomingRoot, "fresh", "fresh-skill", "fresh")
	oldSourceHash, incomingHash := HashDir(old.Dir), HashDir(incoming.Dir)
	unmanaged := filepath.Join(store.Agent("codex").Skills, name)
	writeBatchSkill(t, unmanaged, name, "agent-owned")
	unmanagedHash := HashDir(unmanaged)

	names, err := store.installAndSaveSkills([]FoundSkillFile{incoming, fresh}, skillReplaceLocalSource, NewStringSet("codex", "gemini"), []SkillReplacement{skillReplaceChoice(incoming, name, before.Hash)}, nil)
	if err != nil || !slices.Equal(names, []string{name, "fresh-skill"}) {
		t.Fatalf("install = %v, %v, want [%s fresh-skill]", names, err, name)
	}
	after := store.Skill(name)
	if after == nil || len(store.Lib.Skills) != 2 {
		t.Fatalf("replacement did not update the entry in place: %+v", store.Lib.Skills)
	}
	if after.Enabled != before.Enabled || after.Installed != before.Installed || !reflect.DeepEqual(after.Agents, NewStringSet("claude", "codex", "gemini")) {
		t.Errorf("replacement state = enabled %v, installed %d, agents %v", after.Enabled, after.Installed, after.Agents.Sorted())
	}
	if !reflect.DeepEqual(after.Source, skillReplaceLocalSource(incoming)) || after.SourceName != "" || after.Description != incoming.Meta.Description || after.Updated <= before.Updated || after.Hash != incomingHash {
		t.Errorf("replacement metadata = %+v, source = %+v, want scanned source and refreshed metadata", after, after.Source)
	}
	requireSkillReplaceHash(t, store.SkillDir(name), incomingHash)
	requireSkillReplaceHash(t, old.Dir, oldSourceHash)
	requireSkillReplaceHash(t, incoming.Dir, incomingHash)
	requireSkillReplaceHash(t, unmanaged, unmanagedHash)
	requireSkillReplaceAbsent(t, filepath.Join(store.Agent("codex").Skills, "fresh-skill"))
	if len(store.Lib.Applied) != 0 {
		t.Errorf("install changed applied state: %+v", store.Lib.Applied)
	}
	backupFound := false
	err = filepath.WalkDir(filepath.Join(store.Root, "backups"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == name && HashDir(path) == before.Hash {
			backupFound = true
			return fs.SkipAll
		}
		return nil
	})
	if err != nil || !backupFound {
		t.Errorf("original managed payload backup found = %v, walk error = %v", backupFound, err)
	}
	persisted, err := OpenStore(EnvRooted(home), store.Root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(persisted.Lib, store.Lib) {
		t.Error("saved library differs from the in-memory library after replacement")
	}
}

func TestInstallAndSaveSkillsPersistsConflictChoices(t *testing.T) {
	store, home := newSkillReplaceStore(t)
	const name = "shared-skill"
	oldRoot := filepath.Join(home, "old")
	old := scanSkillReplaceFixture(t, oldRoot, "shared", name, "old")
	other := scanSkillReplaceFixture(t, oldRoot, "other", "other", "other")
	agents := NewStringSet("claude", "codex", "gemini")
	seedSkillReplaceFixture(t, store, old, name, agents.Sorted()...)
	seedSkillReplaceFixture(t, store, other, "other", agents.Sorted()...)
	incoming := scanSkillReplaceFixture(t, filepath.Join(home, "new"), "picked", "Shared Skill", "new")
	choice := skillReplaceChoice(incoming, name, store.Skill(name).Hash)
	var resolutions []ConflictResolution
	unmanaged := make(map[string]string)
	for _, tc := range []struct{ agent, action string }{
		{"claude", "keep"}, {"codex", "delete"}, {"gemini", "replace"},
	} {
		dir := filepath.Join(store.Agent(tc.agent).Skills, name)
		writeBatchSkill(t, dir, name, tc.agent+"-owned")
		unmanaged[dir] = HashDir(dir)
		conflict, err := conflictAt(store, "skills", name, tc.agent)
		if err != nil || conflict == nil {
			t.Fatalf("unmanaged %s conflict = %v, %v", tc.agent, conflict, err)
		}
		resolutions = append(resolutions, ConflictResolution{ResourceConflict: *conflict, Action: tc.action})
	}
	// Keep one agent assigned to the same skill without an associated resolution.
	chosenAgents := NewStringSet("claude", "codex", "gemini", "grok")
	if _, err := store.installAndSaveSkills([]FoundSkillFile{incoming}, skillReplaceLocalSource, chosenAgents, []SkillReplacement{choice}, resolutions); err != nil {
		t.Fatal(err)
	}
	persisted, err := OpenStore(EnvRooted(home), store.Root)
	if err != nil {
		t.Fatal(err)
	}
	for skill, want := range map[string]StringSet{name: NewStringSet("gemini", "grok"), "other": agents} {
		if entry := persisted.Skill(skill); entry == nil || !reflect.DeepEqual(entry.Agents, want) {
			t.Errorf("saved skill %s = %+v, want assignments %v", skill, entry, want.Sorted())
		}
	}
	for dir, hash := range unmanaged {
		requireSkillReplaceHash(t, dir, hash)
	}
	if len(persisted.Lib.Applied) != 0 {
		t.Errorf("helper saved applied changes: %+v", persisted.Lib.Applied)
	}
}

func TestInstallAndSaveSkillsRejectsInvalidReplacements(t *testing.T) {
	for _, test := range []string{
		"stale hash", "missing hash", "missing managed target", "missing managed payload", "case mismatch in choice", "case mismatch in library", "wrong scanned base",
		"ambiguous managed target", "duplicate choice", "duplicate managed target", "duplicate selected path", "unselected path", "already installed source",
	} {
		t.Run(test, func(t *testing.T) {
			store, home := newSkillReplaceStore(t)
			old := scanSkillReplaceFixture(t, filepath.Join(home, "old"), "", "shared-skill", "old")
			seedSkillReplaceFixture(t, store, old, "shared-skill", "claude")
			root := filepath.Join(home, "new")
			incoming := scanSkillReplaceFixture(t, root, "picked", "Shared Skill", "new")
			other := scanSkillReplaceFixture(t, root, "other", "Shared Skill", "other")
			if err := store.Save(); err != nil {
				t.Fatal(err)
			}
			hash := store.Skill("shared-skill").Hash
			selected := []FoundSkillFile{incoming}
			choices := []SkillReplacement{skillReplaceChoice(incoming, "shared-skill", hash)}
			switch test {
			case "stale hash":
				choices[0] = skillReplaceChoice(incoming, "shared-skill", "0000000000000000")
			case "missing hash":
				choices[0] = skillReplaceChoice(incoming, "shared-skill", "")
			case "missing managed target":
				store.Lib.Skills = store.Lib.Skills[:0] // The payload exists, but no library entry owns it.
			case "missing managed payload":
				if err := os.Rename(store.SkillDir("shared-skill"), filepath.Join(home, "moved-payload")); err != nil {
					t.Fatal(err)
				}
			case "case mismatch in choice":
				choices[0] = skillReplaceChoice(incoming, "Shared-Skill", hash)
			case "case mismatch in library":
				store.Skill("shared-skill").Name = "Shared-Skill"
			case "wrong scanned base":
				selected[0] = scanSkillReplaceFixture(t, filepath.Join(home, "different"), incoming.Path, "Different Skill", "different")
			case "ambiguous managed target":
				duplicate := store.Skill("shared-skill").Clone()
				duplicate.Hash = HashDir(other.Dir)
				store.Lib.Skills = append(store.Lib.Skills, duplicate)
			case "duplicate choice":
				choices = append(choices, choices[0])
			case "duplicate managed target":
				selected = append(selected, other)
				choices = append(choices, skillReplaceChoice(other, "shared-skill", hash))
			case "duplicate selected path":
				other.Path = incoming.Path
				selected = append(selected, other)
			case "unselected path":
				selected[0] = other
			case "already installed source":
				seedSkillReplaceFixture(t, store, incoming, "shared-skill-2", "codex")
			}
			before := store.Lib.Clone()
			payloadBefore := HashDir(store.SkillsDir())
			libraryPath := filepath.Join(store.Root, "library.json")
			persistedBefore := readSkillVersionFile(t, libraryPath)

			if names, err := store.installAndSaveSkills(selected, skillReplaceLocalSource, NewStringSet("codex"), choices, nil); err == nil {
				t.Errorf("invalid replacement succeeded with names %v", names)
			}
			if !reflect.DeepEqual(store.Lib, before) {
				t.Error("invalid replacement changed the in-memory library")
			}
			requireSkillReplaceHash(t, store.SkillsDir(), payloadBefore)
			if got := readSkillVersionFile(t, libraryPath); got != persistedBefore {
				t.Error("invalid replacement changed the persisted library")
			}
		})
	}
}

func TestInstallAndSaveSkillsRollsBackMixedChanges(t *testing.T) {
	for _, failSave := range []bool{false, true} {
		label := "processing failure"
		if failSave {
			label = "save failure"
		}
		t.Run(label, func(t *testing.T) {
			store, home := newSkillReplaceStore(t)
			oldRoot, newRoot := filepath.Join(home, "old"), filepath.Join(home, "new")
			old := scanSkillReplaceFixture(t, oldRoot, "old", "shared-skill", "old")
			untouched := scanSkillReplaceFixture(t, oldRoot, "untouched", "untouched", "untouched")
			seedSkillReplaceFixture(t, store, old, "shared-skill", "claude")
			seedSkillReplaceFixture(t, store, untouched, "untouched", "codex")
			if err := store.Save(); err != nil {
				t.Fatal(err)
			}
			incoming := scanSkillReplaceFixture(t, newRoot, "a-replacement", "Shared Skill", "new")
			fresh := scanSkillReplaceFixture(t, newRoot, "b-fresh", "fresh", "fresh")
			selected := []FoundSkillFile{incoming, fresh}
			choices := []SkillReplacement{skillReplaceChoice(incoming, "shared-skill", store.Skill("shared-skill").Hash)}
			// Save sorts library entries and normalizes empty Applied sets before marshal.
			slices.Reverse(store.Lib.Skills)
			store.Lib.Applied["claude"] = Applied{MCP: NewStringSet(), Skills: NewStringSet("shared-skill")}
			if failSave {
				store.Skill("untouched").Source.Kind = "invalid-replacement-test-source"
			} else {
				broken := scanSkillReplaceFixture(t, newRoot, "c-broken", "broken", "broken")
				if err := os.Rename(broken.Dir, broken.Dir+"-moved"); err != nil {
					t.Fatal(err)
				}
				selected = append(selected, broken)
			}
			before := store.Lib.Clone()
			payloadBefore := HashDir(store.SkillsDir())
			libraryPath := filepath.Join(store.Root, "library.json")
			persistedBefore := readSkillVersionFile(t, libraryPath)
			sourceBefore := HashDir(newRoot)

			names, err := store.installAndSaveSkills(selected, skillReplaceLocalSource, NewStringSet("codex"), choices, nil)
			if err == nil {
				t.Fatalf("mixed install succeeded with names %v", names)
			}
			if failSave && !strings.Contains(err.Error(), "invalid-replacement-test-source") {
				t.Errorf("install error = %v, want the Save marshal failure", err)
			}
			if !reflect.DeepEqual(store.Lib, before) {
				t.Errorf("rollback library = %+v, want %+v", store.Lib, before)
			}
			requireSkillReplaceHash(t, store.SkillsDir(), payloadBefore)
			requireSkillReplaceAbsent(t, store.SkillDir("fresh"))
			requireSkillReplaceAbsent(t, store.SkillDir("broken"))
			requireSkillReplaceHash(t, newRoot, sourceBefore)
			if got := readSkillVersionFile(t, libraryPath); got != persistedBefore {
				t.Error("failed install changed the persisted library")
			}
		})
	}
}
