package fsx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
