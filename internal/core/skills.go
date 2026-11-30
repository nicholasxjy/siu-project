package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// SkillMeta holds front-matter metadata extracted from SKILL.md.
type SkillMeta struct {
	Name        string
	Description string
}

var frontMatterFence = regexp.MustCompile(`(?m)^---[ \t]*\r?$`)

// ParseSkillMeta parses YAML front matter `name` and `description` from SKILL.md.
func ParseSkillMeta(text string) SkillMeta {
	if fences := frontMatterFence.FindAllStringIndex(text, 2); len(fences) == 2 && fences[0][0] == 0 {
		var meta SkillMeta
		if yaml.Unmarshal([]byte(text[fences[0][1]:fences[1][0]]), &meta) == nil {
			meta.Name = strings.TrimSpace(meta.Name)
			meta.Description = strings.TrimSpace(meta.Description)
			return meta
		}
	}
	// Older libraries also accept loosely formatted or unterminated headers.
	var meta SkillMeta
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return meta
	}
	current := ""
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if current != "" {
				v := strings.TrimSpace(line)
				if v != "" {
					if current == "name" {
						if meta.Name != "" {
							meta.Name += " "
						}
						meta.Name += v
					} else {
						if meta.Description != "" {
							meta.Description += " "
						}
						meta.Description += v
					}
				}
			}
			continue
		}
		current = ""
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k != "name" && k != "description" {
			continue
		}
		v = strings.TrimSpace(v)
		if v == "" || v == ">" || v == "|" || v == ">-" || v == "|-" {
			current = k
			continue
		}
		u := unquoteFrontMatter(v)
		if k == "name" {
			meta.Name = u
		} else {
			meta.Description = u
		}
	}
	return meta
}

func unquoteFrontMatter(v string) string {
	v = strings.TrimSpace(v)
	for _, q := range []byte{'"', '\''} {
		if len(v) >= 2 && v[0] == q && v[len(v)-1] == q {
			inner := v[1 : len(v)-1]
			inner = strings.ReplaceAll(inner, `\"`, `"`)
			inner = strings.ReplaceAll(inner, "''", "'")
			return inner
		}
	}
	return v
}

// FoundSkillFile represents a skill discovered inside a source tree.
type FoundSkillFile struct {
	Path string
	Dir  string
	Meta SkillMeta
}

// Name returns the skill's sanitized name (from front matter or folder name).
func (f FoundSkillFile) Name() string {
	n := SanitizeSkillName(f.Meta.Name)
	if n != "" {
		return n
	}
	return SanitizeSkillName(lastPathPart(f.Path))
}

func lastPathPart(p string) string {
	if idx := strings.LastIndexByte(p, '/'); idx >= 0 {
		return p[idx+1:]
	}
	return p
}

// SanitizeSkillName normalizes a name into a safe lowercase key/folder name.
func SanitizeSkillName(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
		default:
			b.WriteByte('-')
		}
	}
	trimmed := strings.Trim(b.String(), "-_")
	if len(trimmed) > 64 {
		trimmed = trimmed[:64]
	}
	return trimmed
}

// FindSkills locates every folder containing SKILL.md under root (up to depth 6),
// not descending inside a skill's own folder.
func FindSkills(root string) []FoundSkillFile {
	var out []FoundSkillFile
	walkSkills(root, root, 0, &out)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func walkSkills(root, dir string, depth int, out *[]FoundSkillFile) {
	if depth > 6 {
		return
	}
	skillMD := filepath.Join(dir, "SKILL.md")
	if info, err := os.Stat(skillMD); err == nil && info.Mode().IsRegular() {
		b, _ := os.ReadFile(skillMD)
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			rel = dir
		}
		if rel == "." {
			rel = ""
		}
		rel = filepath.ToSlash(rel)
		*out = append(*out, FoundSkillFile{
			Path: rel,
			Dir:  dir,
			Meta: ParseSkillMeta(string(b)),
		})
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || name == "node_modules" || name == "target" {
			continue
		}
		if e.IsDir() {
			walkSkills(root, filepath.Join(dir, name), depth+1, out)
		}
	}
}

// HashDir computes a deterministic 16-hex-char SHA-256 prefix over all file
// paths and contents inside dir (skipping .git).
func HashDir(dir string) string {
	var files []string
	collectHashFiles(dir, dir, &files)
	sort.Strings(files)
	h := sha256.New()
	for _, rel := range files {
		h.Write([]byte(rel))
		h.Write([]byte{0})
		data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		h.Write(data)
		h.Write([]byte{0})
	}
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:8])
}

func collectHashFiles(root, dir string, out *[]string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		p := filepath.Join(dir, name)
		mode := e.Type()
		if mode.IsDir() {
			if name != ".git" {
				collectHashFiles(root, p, out)
			}
		} else if mode.IsRegular() {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				rel = p
			}
			*out = append(*out, filepath.ToSlash(rel))
		}
	}
}

// CopyDir copies src to dst recursively, skipping .git and dereferencing file symlinks.
func CopyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("%s: %w", dst, err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		from := filepath.Join(src, name)
		to := filepath.Join(dst, name)
		mode := e.Type()
		if mode.IsDir() {
			if name != ".git" {
				if err := CopyDir(from, to); err != nil {
					return err
				}
			}
		} else if isCopyableFile(from, mode) {
			if err := copyFile(from, to); err != nil {
				return err
			}
		}
	}
	return nil
}

func isCopyableFile(path string, mode os.FileMode) bool {
	if mode.IsRegular() {
		return true
	}
	if mode&os.ModeSymlink != 0 {
		info, err := os.Stat(path)
		return err == nil && info.Mode().IsRegular()
	}
	return false
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("%s: %w", src, err)
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return fmt.Errorf("%s: %w", src, err)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("%s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return fmt.Errorf("%s: %w", dst, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("%s: %w", dst, err)
	}
	return nil
}

// withSkillName edits only the installed copy's YAML header. Keep the Markdown body byte-for-byte.
func withSkillName(data []byte, name string) ([]byte, error) {
	fences := frontMatterFence.FindAllIndex(data, 2)
	if len(fences) == 0 || fences[0][0] != 0 {
		return append([]byte("---\nname: "+name+"\n---\n"), data...), nil
	}
	if len(fences) != 2 {
		return nil, fmt.Errorf("SKILL.md has an unterminated YAML header")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data[fences[0][1]:fences[1][0]], &doc); err != nil {
		return nil, fmt.Errorf("invalid SKILL.md header: %w", err)
	}
	fields := &yaml.Node{Kind: yaml.MappingNode}
	if len(doc.Content) != 0 {
		fields = doc.Content[0]
	}
	if fields.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("SKILL.md header must be a YAML mapping")
	}
	var value *yaml.Node
	for i := 0; i < len(fields.Content); i += 2 {
		if fields.Content[i].Value == "name" {
			if value != nil {
				return nil, fmt.Errorf("SKILL.md header contains duplicate name fields")
			}
			value = fields.Content[i+1]
		}
	}
	if value == nil {
		value = &yaml.Node{}
		fields.Content = append(fields.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "name"}, value)
	}
	value.SetString(name)
	header, err := yaml.Marshal(fields)
	if err != nil {
		return nil, err
	}
	if bytes.HasSuffix(data[:fences[0][1]], []byte("\r")) {
		header = bytes.ReplaceAll(header, []byte("\n"), []byte("\r\n"))
	}
	out := append(bytes.Clone(data[:fences[0][1]+1]), header...)
	return append(out, data[fences[1][0]:]...), nil
}

func readSkillVersion(dir, alias string) (SkillVersionDTO, error) {
	path := filepath.Join(dir, "SKILL.md")
	info, err := os.Stat(path)
	if err != nil {
		return SkillVersionDTO{}, err
	}
	if !info.Mode().IsRegular() {
		return SkillVersionDTO{}, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return SkillVersionDTO{}, err
	}
	if alias != "" {
		data, err = withSkillName(data, alias)
		if err != nil {
			return SkillVersionDTO{}, fmt.Errorf("%s: %w", path, err)
		}
	}
	hash, err := hashSkillPayload(dir, data)
	if err != nil {
		return SkillVersionDTO{}, err
	}
	return SkillVersionDTO{Version: parseSkillVersion(data), Hash: hash}, nil
}

func parseSkillVersion(data []byte) string {
	fences := frontMatterFence.FindAllIndex(data, 2)
	if len(fences) != 2 || fences[0][0] != 0 {
		return ""
	}
	// Decode version fields independently from the metadata used by discovery.
	var fields struct {
		Version  yaml.Node
		Metadata yaml.Node
	}
	if err := yaml.Unmarshal(data[fences[0][1]:fences[1][0]], &fields); err != nil {
		return ""
	}
	if version := scalarVersion(&fields.Version); version != "" {
		return version
	}
	var metadata struct{ Version yaml.Node }
	if err := fields.Metadata.Decode(&metadata); err != nil {
		return ""
	}
	return scalarVersion(&metadata.Version)
}

func scalarVersion(node *yaml.Node) string {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node.Kind == yaml.ScalarNode && node.ShortTag() != "!!null" {
		return strings.TrimSpace(node.Value)
	}
	return ""
}

// hashSkillPayload hashes the files CopyDir would install using the HashDir
// format. A non-nil markdown replaces the root SKILL.md during hashing.
func hashSkillPayload(dir string, markdown []byte) (string, error) {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if isCopyableFile(path, entry.Type()) {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, rel := range files {
		h.Write([]byte(rel))
		h.Write([]byte{0})
		if rel == "SKILL.md" && markdown != nil {
			h.Write(markdown)
		} else {
			path := filepath.Join(root, filepath.FromSlash(rel))
			f, err := os.Open(path)
			if err != nil {
				return "", err
			}
			_, err = io.Copy(h, f)
			_ = f.Close()
			if err != nil {
				return "", fmt.Errorf("%s: %w", path, err)
			}
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)[:8]), nil
}

func replaceSkillDir(src, dst string, aliased bool) (UpdateOutcome, error) {
	existing := isFile(filepath.Join(dst, "SKILL.md"))
	if existing && !aliased {
		hash, err := hashSkillPayload(src, nil)
		if err != nil {
			return 0, err
		}
		if hash == HashDir(dst) {
			return UpdateOutcomeUpToDate, nil
		}
	}
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return 0, err
	}
	work, err := os.MkdirTemp(parent, ".skill-*")
	if err != nil {
		return 0, err
	}
	keepBackup := false
	defer func() {
		if !keepBackup {
			_ = os.RemoveAll(work)
		}
	}()
	tmp := filepath.Join(work, "new")
	if err := CopyDir(src, tmp); err != nil {
		return 0, err
	}
	if aliased {
		path := filepath.Join(tmp, "SKILL.md")
		data, err := os.ReadFile(path)
		if err != nil {
			return 0, err
		}
		data, err = withSkillName(data, filepath.Base(dst))
		if err != nil {
			return 0, err
		}
		if err := WriteAtomic(path, data); err != nil {
			return 0, err
		}
		if existing && HashDir(tmp) == HashDir(dst) {
			return UpdateOutcomeUpToDate, nil
		}
	}
	old := filepath.Join(work, "old")
	err = os.Rename(dst, old)
	hadOld := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		if hadOld {
			if restoreErr := os.Rename(old, dst); restoreErr != nil {
				keepBackup = true
				return 0, errors.Join(err, fmt.Errorf("previous skill retained at %s: %w", old, restoreErr))
			}
		}
		return 0, err
	}
	return UpdateOutcomeUpdated, nil
}

// LinksTo reports whether p is a symlink/junction pointing to target.
func LinksTo(p, target string) bool {
	t, err := os.Readlink(p)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(p), t)
	}
	return samePath(t, target)
}

func samePath(a, b string) bool {
	ca, errA := filepath.EvalSymlinks(a)
	cb, errB := filepath.EvalSymlinks(b)
	if errA == nil && errB == nil {
		return ca == cb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func isLink(p string) bool {
	_, err := os.Readlink(p)
	return err == nil
}
