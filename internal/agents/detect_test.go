package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRoot(t *testing.T) {
	base := filepath.Join("home", "u")
	cases := []struct{ in, want string }{
		{filepath.Join(base, ".claude", "skills"), filepath.Join(base, ".claude")},
		{filepath.Join(base, ".config", "opencode", "skills"), filepath.Join(base, ".config", "opencode")},
		{filepath.Join(base, ".config", "magpie", "library"), filepath.Join(base, ".config", "magpie")},
		{filepath.Join(base, ".claude"), ""},
		{filepath.Join(base, "skills-v2"), ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := Root(tc.in); got != tc.want {
			t.Errorf("Root(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHasSubstance(t *testing.T) {
	home := t.TempDir()

	// 只有 skills 的空壳：安装器留下的，不算安装证据。
	shell := filepath.Join(home, "shell")
	if err := os.MkdirAll(filepath.Join(shell, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if HasSubstance(shell) {
		t.Error("dir with only skills should have no substance")
	}

	// 带真实配置的根：算数。
	real := filepath.Join(home, "real")
	if err := os.MkdirAll(filepath.Join(real, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "settings.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !HasSubstance(real) {
		t.Error("dir with config should have substance")
	}

	// 不存在的目录按无内容处理。
	if HasSubstance(filepath.Join(home, "missing")) {
		t.Error("missing dir should have no substance")
	}
}

func TestInstalledBySkillsDir(t *testing.T) {
	home := t.TempDir()
	skills := filepath.Join(home, ".demo", "skills")
	if err := os.MkdirAll(skills, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := CatalogEntry{ID: "demo", Name: "Demo", Path: "~/.demo/skills"}
	if !Installed(entry, func(v string) string { return expandHome(home, v) }) {
		t.Fatal("existing skills dir should count as installed")
	}
}

func TestInstalledByRootWithoutSkills(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".demo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "config.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	entry := CatalogEntry{ID: "demo", Name: "Demo", Path: "~/.demo/skills"}
	if !Installed(entry, func(v string) string { return expandHome(home, v) }) {
		t.Fatal("config root without skills should count as installed")
	}
}

func TestInstalledRejectsShellOnlyRoot(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".demo", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	entry := CatalogEntry{ID: "demo", Name: "Demo", Path: "~/.demo/library"}
	if Installed(entry, func(v string) string { return expandHome(home, v) }) {
		t.Fatal("root holding only a skills shell should not count")
	}
}

func TestInstalledByBinary(t *testing.T) {
	home := t.TempDir()
	// 造一个临时目录当作 PATH，放一个假命令进去。
	binDir := t.TempDir()
	name := "xsv-detect-test-bin"
	file := filepath.Join(binDir, name)
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(file, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	entry := CatalogEntry{ID: "demo", Name: "Demo", Path: "~/.demo/skills", Bins: []string{name}}
	if !Installed(entry, func(v string) string { return expandHome(home, v) }) {
		t.Fatalf("binary %q on PATH should count as installed", name)
	}
}

func TestInstalledNotPresent(t *testing.T) {
	home := t.TempDir()
	entry := CatalogEntry{ID: "demo", Name: "Demo", Path: "~/.demo/skills", Bins: []string{"definitely-not-a-real-binary-xyz"}}
	if Installed(entry, func(v string) string { return expandHome(home, v) }) {
		t.Fatal("nothing present should not count as installed")
	}
}

func expandHome(home, value string) string {
	if len(value) >= 2 && value[:2] == "~/" {
		return filepath.Join(home, value[2:])
	}
	return value
}
