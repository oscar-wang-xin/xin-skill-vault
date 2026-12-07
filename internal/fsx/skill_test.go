package fsx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadSkillParsesFrontmatterAndHash(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "demo")
	writeFile(t, filepath.Join(dir, "SKILL.md"), `---
name: Demo Skill
description: A short description
version: 1.2.3
tags: "alpha, beta"
metadata:
  tags: [gamma]
---

# body
`)
	writeFile(t, filepath.Join(dir, "notes.md"), "notes")
	writeFile(t, filepath.Join(dir, ".git", "config"), "ignored")

	meta, err := ReadSkill(dir)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Name != "Demo Skill" || meta.Description != "A short description" || meta.Version != "1.2.3" {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	if len(meta.Tags) != 3 || meta.Tags[0] != "alpha" || meta.Tags[2] != "gamma" {
		t.Fatalf("tags = %v", meta.Tags)
	}
	if meta.FileCount != 2 || meta.SizeBytes == 0 || len(meta.Hash) != 64 {
		t.Fatalf("hash metadata wrong: %+v", meta)
	}

	before := meta.Hash
	writeFile(t, filepath.Join(dir, "notes.md"), "changed")
	again, err := ReadSkill(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.Hash == before {
		t.Fatal("hash should change when content changes")
	}
}

func TestParseFrontmatterErrors(t *testing.T) {
	if _, err := ParseFrontmatter([]byte("no frontmatter")); err == nil {
		t.Fatal("expected missing opening error")
	}
	if _, err := ParseFrontmatter([]byte("---\nname: x\n")); err == nil || !strings.Contains(err.Error(), "closing") {
		t.Fatalf("expected closing error, got %v", err)
	}
}

func TestReadSkillRequiresSkillFile(t *testing.T) {
	if _, err := ReadSkill(t.TempDir()); err != ErrNoSkillFile {
		t.Fatalf("err = %v, want ErrNoSkillFile", err)
	}
}

func TestParseFrontmatterToleratesDuplicateTopLevelKey(t *testing.T) {
	raw := []byte("---\nname: Demo\ndescription: first\ncategory: writing\ncategory: duplicate\nversion: 1.0.0\n---\n\nbody\n")
	meta, err := ParseFrontmatter(raw)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Name != "Demo" || meta.Description != "first" || meta.Version != "1.0.0" {
		t.Fatalf("unexpected meta: %+v", meta)
	}
}

func TestReadSkillFollowsDirectoryLink(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	writeFile(t, filepath.Join(source, "SKILL.md"), "---\nname: Linked\ndescription: linked skill\n---\n\nbody\n")
	link := filepath.Join(root, "linked")
	if err := LinkDir(source, link, "junction"); err != nil {
		t.Skipf("directory link unavailable: %v", err)
	}
	meta, err := ReadSkill(link)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Slug != "linked" || meta.Name != "Linked" || len(meta.Hash) != 64 {
		t.Fatalf("unexpected linked meta: %+v", meta)
	}
}

// 并发读取必须保持输入顺序，否则扫描结果会随调度变化。
func TestReadSkillsKeepsOrder(t *testing.T) {
	root := t.TempDir()
	names := []string{"b-skill", "a-skill", "c-skill", "no-skill"}
	dirs := make([]string, 0, len(names))
	for _, name := range names {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if name != "no-skill" {
			writeFile(t, filepath.Join(dir, "SKILL.md"), "---\nname: "+name+"\n---\n")
		}
		dirs = append(dirs, dir)
	}

	reads := ReadSkills(dirs, 3, nil)
	if len(reads) != len(dirs) {
		t.Fatalf("results = %d, want %d", len(reads), len(dirs))
	}
	for i, read := range reads {
		if read.Dir != dirs[i] {
			t.Fatalf("result %d dir = %q, want %q", i, read.Dir, dirs[i])
		}
	}
	if reads[0].Meta.Slug != "b-skill" || reads[1].Meta.Slug != "a-skill" {
		t.Fatalf("unexpected order: %q, %q", reads[0].Meta.Slug, reads[1].Meta.Slug)
	}
	// 没有 SKILL.md 的目录要把错误带回来，交给调用方决定跳过还是记录。
	if !errors.Is(reads[3].Err, ErrNoSkillFile) {
		t.Fatalf("missing skill file error = %v", reads[3].Err)
	}
}

func TestDirFingerprintTracksContentAndMtime(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "demo")
	writeFile(t, filepath.Join(dir, "SKILL.md"), "---\nname: demo\n---\n")
	writeFile(t, filepath.Join(dir, "notes.md"), "hello")

	first, size, files, err := DirFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if files != 2 || size == 0 {
		t.Fatalf("files = %d, size = %d", files, size)
	}

	again, _, _, err := DirFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Fatalf("fingerprint changed without edits: %q -> %q", first, again)
	}

	// 大小变化必须被识别。
	writeFile(t, filepath.Join(dir, "notes.md"), "hello world")
	bigger, _, _, err := DirFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if bigger == first {
		t.Fatal("fingerprint did not change after content size changed")
	}

	// 只有 mtime 变化也必须被识别：原地改写同尺寸内容不会变大小。
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(filepath.Join(dir, "notes.md"), future, future); err != nil {
		t.Fatal(err)
	}
	touched, _, _, err := DirFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if touched == bigger {
		t.Fatal("fingerprint did not change after mtime changed")
	}
}

func TestReadSkillWithCacheReusesHashOnlyOnFingerprintMatch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "demo")
	writeFile(t, filepath.Join(dir, "SKILL.md"), "---\nname: demo\n---\nbody")

	first, err := ReadSkill(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first.Fingerprint == "" || first.Hash == "" {
		t.Fatal("fingerprint and hash must be set")
	}

	cached, err := ReadSkillWithCache(dir, first.Fingerprint, "cached-hash")
	if err != nil {
		t.Fatal(err)
	}
	if cached.Hash != "cached-hash" {
		t.Fatalf("hash = %q, want cached value", cached.Hash)
	}

	stale, err := ReadSkillWithCache(dir, "stale-fingerprint", "cached-hash")
	if err != nil {
		t.Fatal(err)
	}
	if stale.Hash == "cached-hash" {
		t.Fatal("stale fingerprint must fall back to hashing")
	}
	if stale.Hash != first.Hash {
		t.Fatalf("hash = %q, want %q", stale.Hash, first.Hash)
	}
}
