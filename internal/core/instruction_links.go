package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Compare directory entries without following the final symlink. Hard links in
// different agent directories can be renamed independently.
func sameInstructionEntry(a, b string) bool {
	if a == b {
		return true
	}
	if !strings.EqualFold(filepath.Base(a), filepath.Base(b)) {
		return false
	}
	aDir, _ := filepath.Split(a)
	bDir, _ := filepath.Split(b)
	ad, _ := os.Stat(aDir)
	bd, _ := os.Stat(bDir)
	af, _ := os.Lstat(a)
	bf, _ := os.Lstat(b)
	return os.SameFile(ad, bd) && os.SameFile(af, bf)
}

type instructionLink struct {
	path   string
	target string
}

// Find the last symlink before from, if this chain passes through it.
func instructionLinkTo(path, from string) (instructionLink, error) {
	for seen := NewStringSet(); !seen.Has(path); {
		seen.Add(path)
		info, err := os.Lstat(path)
		if err != nil {
			return instructionLink{}, err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return instructionLink{}, nil
		}
		target, err := os.Readlink(path)
		if err != nil {
			return instructionLink{}, err
		}
		next := target
		if !filepath.IsAbs(target) {
			dir, _ := filepath.Split(path)
			next = dir + target
		}
		if sameInstructionEntry(next, from) {
			return instructionLink{path, target}, nil
		}
		path = next
	}
	return instructionLink{}, fmt.Errorf("指令文件存在循环链接：%s", path)
}

func instructionLinksTo(files []AgentInstructionDTO, id, from string, restoring bool) ([]instructionLink, error) {
	var peers []string
	for _, file := range files {
		if file.ID == id {
			continue
		}
		for _, path := range []string{file.Path, disabledInstructionPath(file.Path)} {
			if sameInstructionEntry(path, from) {
				if !restoring {
					return nil, fmt.Errorf("%s 也在使用这个路径。请先为两个 Agent 配置独立的指令文件，再操作共享文件。", file.Agent)
				}
				continue
			}
			peers = append(peers, path)
		}
	}
	info, err := os.Stat(from)
	if err != nil {
		return nil, err
	}
	var links []instructionLink
	for _, path := range peers {
		if peer, err := os.Stat(path); err != nil || !os.SameFile(info, peer) {
			continue
		}
		link, err := instructionLinkTo(path, from)
		if err != nil {
			return nil, err
		}
		if link.path == "" {
			continue
		}
		i := slices.IndexFunc(peers, func(peer string) bool { return sameInstructionEntry(peer, link.path) })
		if i < 0 {
			return nil, fmt.Errorf("共享指令文件经过未托管的符号链接 %s，请先让 Agent 的指令文件直接链接到 %s。", link.path, from)
		}
		link.path = peers[i]
		if !slices.Contains(links, link) {
			links = append(links, link)
		}
	}
	return links, nil
}

func (link instructionLink) targetWithName(name string) string {
	dir, _ := filepath.Split(link.target)
	return dir + name
}

func (link instructionLink) replaceTarget(expected, target string) error {
	dir, err := os.MkdirTemp(filepath.Dir(link.path), ".siu-link-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "link")
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	current, err := os.Readlink(link.path)
	if err != nil {
		return err
	}
	if current != expected {
		return fmt.Errorf("指令文件链接已被其他程序更改：%s", link.path)
	}
	return os.Rename(tmp, link.path)
}

func moveInstruction(files []AgentInstructionDTO, id, from, to string) error {
	links, err := instructionLinksTo(files, id, from, from == disabledInstructionPath(to))
	if err != nil {
		return err
	}
	if len(links) == 0 {
		return os.Rename(from, to)
	}
	// Both names must resolve while switching the other agents' links. The
	// final rename replaces this temporary symlink with the original entry.
	if err := os.Symlink(filepath.Base(from), to); err != nil {
		return err
	}
	var switched int
	name := filepath.Base(to)
	for _, link := range links {
		if err = link.replaceTarget(link.target, link.targetWithName(name)); err != nil {
			break
		}
		switched++
	}
	if err == nil {
		err = os.Rename(from, to)
	}
	if err != nil {
		var rollbackErr error
		for _, link := range links[:switched] {
			rollbackErr = errors.Join(rollbackErr, link.replaceTarget(link.targetWithName(name), link.target))
		}
		if rollbackErr == nil {
			rollbackErr = os.Remove(to)
		}
		return errors.Join(err, rollbackErr)
	}
	return nil
}
