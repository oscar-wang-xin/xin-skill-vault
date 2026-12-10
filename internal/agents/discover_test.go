package agents

import (
	"os"
	"path/filepath"
	"testing"
)

/** 在 dir 下造一个技能：<dir>/<name>/SKILL.md */
func makeSkill(t *testing.T, dir, name string) {
	t.Helper()
	target := filepath.Join(dir, name)
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("---\nname: "+name+"\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// discoverHome 只在临时家目录里扫描，不碰真实的 AppData 与 .config。
func discoverHome(t *testing.T, home string) []DiscoveredDir {
	t.Helper()
	roots := []string{home, filepath.Join(home, ".config")}
	// 一级与二级目录都加入候选根：技能目录可能挂在任一层下面。
	for _, first := range listDirs(home) {
		base := filepath.Join(home, first)
		roots = append(roots, base)
		for _, second := range listDirs(base) {
			roots = append(roots, filepath.Join(base, second))
		}
	}
	return discoverIn(roots)
}

func TestDiscoverFindsNestedSkillDirs(t *testing.T) {
	home := t.TempDir()

	// 一级：~/.alpha/skills
	makeSkill(t, filepath.Join(home, ".alpha", "skills"), "one")
	// 二级容器：~/.config/beta/skills
	makeSkill(t, filepath.Join(home, ".config", "beta", "skills"), "two")
	// 三级容器：~/.gamma/agent/skills
	makeSkill(t, filepath.Join(home, ".gamma", "agent", "skills"), "three")

	found := discoverHome(t, home)
	paths := make(map[string]bool, len(found))
	for _, item := range found {
		paths[item.Path] = true
	}

	for _, want := range []string{
		filepath.Join(home, ".alpha", "skills"),
		filepath.Join(home, ".config", "beta", "skills"),
		filepath.Join(home, ".gamma", "agent", "skills"),
	} {
		if !paths[want] {
			t.Errorf("missing discovered dir %s (got %v)", want, paths)
		}
	}
}

func TestDiscoverIgnoresEmptyShells(t *testing.T) {
	home := t.TempDir()
	// 只有空 skills 目录、没有任何 SKILL.md 的壳。
	if err := os.MkdirAll(filepath.Join(home, ".empty", "skills", "dead"), 0o755); err != nil {
		t.Fatal(err)
	}
	if found := discoverHome(t, home); len(found) != 0 {
		t.Fatalf("shell dir should be ignored, got %+v", found)
	}
}

func TestDiscoverCountsAndSamples(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".demo", "skills")
	for _, name := range []string{"aaa", "bbb", "ccc", "ddd", "eee"} {
		makeSkill(t, dir, name)
	}

	found := discoverHome(t, home)
	if len(found) != 1 {
		t.Fatalf("want 1 dir, got %d: %+v", len(found), found)
	}
	if found[0].Count != 5 {
		t.Errorf("count = %d, want 5", found[0].Count)
	}
	if len(found[0].Sample) != 4 {
		t.Errorf("sample size = %d, want 4 (limit)", len(found[0].Sample))
	}
	if found[0].Named() != "demo" {
		t.Errorf("name = %q, want demo", found[0].Named())
	}
}

func TestDiscoverSkipsHeavyDirs(t *testing.T) {
	home := t.TempDir()
	makeSkill(t, filepath.Join(home, "node_modules", "pkg", "skills"), "noise")
	if found := discoverHome(t, home); len(found) != 0 {
		t.Fatalf("node_modules should be skipped, got %+v", found)
	}
}
