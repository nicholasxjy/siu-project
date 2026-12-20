package core

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/mod/semver"
)

// The source is a comparison key only. Never put MCP package arguments or
// image references into the redacted conflict preview.
type conflictVersion struct {
	source string
	number string
}

// Package specs and tags can contain arbitrary values, including credentials.
// Only expose numeric releases and familiar prerelease suffixes.
var releaseNumber = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+){0,3}([.-]?(alpha|beta|rc|dev|preview|post|a|b)([.-]?[0-9]+)?)?$`)

func mcpConflictVersion(server Server) conflictVersion {
	plan := PlanServerUpdate(&server)
	var v conflictVersion
	switch plan.Kind {
	case PlanPackage:
		v.source = "npm:" + plan.PkgName
		if plan.Eco == EcoPypi {
			v.source = "pypi:" + plan.PkgName
		}
		v.number = plan.Version
	case PlanImage:
		colon := strings.LastIndexByte(plan.Spec, ':')
		if colon <= strings.LastIndexByte(plan.Spec, '/') || strings.Contains(plan.Spec, "@") {
			return conflictVersion{}
		}
		v.source = "docker:" + plan.Spec[:colon]
		v.number = plan.Spec[colon+1:]
	}
	if len(v.number) > 64 || !releaseNumber.MatchString(v.number) {
		return conflictVersion{}
	}
	return v
}

func summarizeLocalSkill(dir, link string) (string, conflictVersion) {
	summary := "本地 Skill 目录"
	if link != "" {
		summary = "符号链接"
	}
	file, err := os.Open(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return summary, conflictVersion{}
	}
	defer file.Close()
	// Only the header is needed, even for a large Markdown document.
	data, err := io.ReadAll(io.LimitReader(file, 64*1024))
	if err != nil {
		return summary, conflictVersion{}
	}
	meta := ParseSkillMeta(string(data))
	if desc := []rune(meta.Description); len(desc) > 80 {
		summary = string(desc[:80]) + "…"
	} else if len(desc) > 0 {
		summary = meta.Description
	}
	version := parseSkillVersion(data)
	if version != "" && len(version) <= 64 && strings.IndexFunc(version, unicode.IsControl) < 0 {
		return summary, conflictVersion{source: meta.Name, number: version}
	}
	if info, err := file.Stat(); err == nil {
		summary += " · SKILL.md 修改于 " + info.ModTime().Format("2006-01-02 15:04")
	}
	return summary, conflictVersion{}
}

// Only rank the displayed copies of one resource. Modification times and
// content hashes cannot establish release order, even when one file is newer.
func latestConflictVersion(versions map[string]conflictVersion) string {
	if len(versions) < 2 {
		return ""
	}
	var source, highest, winner string
	for id, v := range versions {
		if highest != "" && source != v.source {
			return ""
		}
		number := "v" + strings.TrimPrefix(v.number, "v")
		// PEP 440 suffixes have different precedence from SemVer (e.g.
		// post1 follows a final release and rc10 follows rc2). Only compare
		// plain numeric Python releases, while still displaying other pins.
		if strings.HasPrefix(v.source, "pypi:") && strings.ContainsAny(number, "-+") {
			return ""
		}
		if !semver.IsValid(number) {
			return ""
		}
		switch semver.Compare(number, highest) {
		case 1:
			source, highest, winner = v.source, number, id
		case 0:
			winner = ""
		}
	}
	return winner
}
