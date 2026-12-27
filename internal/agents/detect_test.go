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

	// 空配置根：刚装好还没运行，算存在。
	empty := filepath.Join(home, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if !HasSubstance(empty) {
		t.Error("empty config root should count as present")
	}

	// 只有 skills 的空壳：安装器留下的，不算安装证据。
	shell := filepath.Join(home, "shell")
	if err := os.MkdirAll(filepath.Join(shell, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if HasSubstance(shell) {
		t.Error("dir with only skills should have no substance")
	}

	// 只有运行残留目录：卸载后留下的，不算安装证据。
	leftover := filepath.Join(home, "leftover")
	for _, name := range []string{"skills", "logs", "debug", "cache", "diagnostics"} {
		if err := os.MkdirAll(filepath.Join(leftover, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if HasSubstance(leftover) {
		t.Error("dir with only skills and runtime leftovers should have no substance")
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

// 安装器预建的空 skills 目录不能误判成 Agent 已安装，应记为疑似残留。
func TestInstalledRejectsSkillsShellAndReportsResidual(t *testing.T) {
	home := t.TempDir()
	skills := filepath.Join(home, ".demo", "skills")
	if err := os.MkdirAll(skills, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := CatalogEntry{ID: "demo", Name: "Demo", Path: "~/.demo/skills"}
	expand := func(v string) string { return expandHome(home, v) }
	if Installed(entry, expand) {
		t.Fatal("skills shell alone should not count as installed")
	}
	if !Residual(entry, expand) {
		t.Fatal("skills shell alone should be reported as residual")
	}
}

// 卸载后只剩 logs/debug/cache 等运行目录，同样只是残留。
func TestInstalledRejectsLeftoverOnlyRoot(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"skills", "logs", "debug", "cache"} {
		if err := os.MkdirAll(filepath.Join(home, ".demo", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	entry := CatalogEntry{ID: "demo", Name: "Demo", Path: "~/.demo/skills"}
	expand := func(v string) string { return expandHome(home, v) }
	if Installed(entry, expand) {
		t.Fatal("runtime leftovers alone should not count as installed")
	}
	if !Residual(entry, expand) {
		t.Fatal("runtime leftovers alone should be reported as residual")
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
	expand := func(v string) string { return expandHome(home, v) }
	if !Installed(entry, expand) {
		t.Fatalf("binary %q on PATH should count as installed", name)
	}
	if Residual(entry, expand) {
		t.Fatal("binary-only agent should not be reported as residual")
	}
}

func TestInstalledNotPresent(t *testing.T) {
	home := t.TempDir()
	entry := CatalogEntry{ID: "demo", Name: "Demo", Path: "~/.demo/skills", Bins: []string{"definitely-not-a-real-binary-xyz"}}
	expand := func(v string) string { return expandHome(home, v) }
	if Installed(entry, expand) {
		t.Fatal("nothing present should not count as installed")
	}
	if Residual(entry, expand) {
		t.Fatal("nothing present should not be reported as residual")
	}
}

// 常驻桌面进程的 PATH 可能滞后于新装工具，用户工具目录应作为兜底。
func TestBinAtUserToolDir(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "xsv-bin-lookup-test-4f9a"
	file := filepath.Join(binDir, name)
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(file, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", "")

	entry := CatalogEntry{ID: "demo", Name: "Demo", Path: "~/.demo/skills", Bins: []string{name}}
	expand := func(v string) string { return expandHome(home, v) }
	if got := binAt(name, home); got == "" {
		t.Fatalf("expected to find %s in user tool dir", name)
	}
	if !Installed(entry, expand) {
		t.Fatal("agent with binary in user tool dir should count as installed")
	}
}

// 同名命令被 BinNot 排除时，不应把别的程序误认成本 Agent。
func TestOwnBinRespectsBinNot(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "xsv-bin-not-test-7c2e"
	file := filepath.Join(binDir, name)
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(file, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", "")

	entry := CatalogEntry{
		ID: "demo", Name: "Demo", Path: "~/.demo/skills",
		Bins:   []string{name},
		BinNot: func(string) bool { return true },
	}
	if got := ownBin(entry, home); got != "" {
		t.Fatalf("BinNot should reject the binary, got %q", got)
	}
	if Installed(entry, func(v string) string { return expandHome(home, v) }) {
		t.Fatal("rejected binary should not count as installed")
	}
}

// 注册表 PATH 读取在两平台都不应 panic；具体值依赖本机环境，不作断言。
func TestRegistryPATHSafe(t *testing.T) {
	_ = registryPATH()
}

func expandHome(home, value string) string {
	if len(value) >= 2 && value[:2] == "~/" {
		return filepath.Join(home, value[2:])
	}
	return value
}
