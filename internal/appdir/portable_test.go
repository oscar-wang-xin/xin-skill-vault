package appdir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortableLayout(t *testing.T) {
	root := filepath.Join(t.TempDir(), "XinSkillVault")
	paths := Portable(filepath.Join(root, "data"))

	if !paths.Portable {
		t.Fatal("Portable 标记应为 true")
	}
	if want := filepath.Join(root, "data", "skills"); paths.Skills != want {
		t.Fatalf("Skills = %q，期望 %q", paths.Skills, want)
	}
	if want := filepath.Join(root, "data", "skills", ".disabled"); paths.DisabledSkills != want {
		t.Fatalf("DisabledSkills = %q，期望 %q", paths.DisabledSkills, want)
	}
	if want := filepath.Join(root, "data", "config.json"); paths.ConfigFile != want {
		t.Fatalf("ConfigFile = %q，期望 %q", paths.ConfigFile, want)
	}
	if paths.AppDir != filepath.Join(root, "data") {
		t.Fatalf("AppDir = %q", paths.AppDir)
	}
	// 扁平布局：不该出现 .xin / .xin-skill-vault 这种隐藏目录。
	for _, p := range []string{paths.Skills, paths.Prompts, paths.AppDir} {
		if filepath.Base(p) == ".xin" || filepath.Base(p) == ".xin-skill-vault" {
			t.Fatalf("%q 仍是家目录布局", p)
		}
	}
}

func TestResolveUsesPortableMarker(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "xinskillvault.exe")
	if err := os.WriteFile(exe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	original := executablePath
	executablePath = func() (string, error) { return exe, nil }
	t.Cleanup(func() { executablePath = original })

	// 没有标记文件：不走便携。
	if _, ok := portableDataDir(); ok {
		t.Fatal("没有 portable.txt 时不应进入便携模式")
	}

	// 有标记文件：数据目录在程序旁边。
	if err := os.WriteFile(filepath.Join(dir, "portable.txt"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	dataDir, ok := portableDataDir()
	if !ok {
		t.Fatal("有 portable.txt 时应进入便携模式")
	}
	if want := filepath.Join(dir, "data"); dataDir != want {
		t.Fatalf("数据目录 = %q，期望 %q", dataDir, want)
	}

	paths, err := Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if !paths.Portable || paths.AppDir != dataDir {
		t.Fatalf("Resolve 未采用便携布局：%+v", paths)
	}
}

// P0-2：XIN_HOME 覆盖数据根后，按便携/家目录布局分别解析配置与技能目录。
func TestResolveOverrideXINHomeLayouts(t *testing.T) {
	portable := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(filepath.Join(portable, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(portable, "config.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := ResolveOverride(portable)
	if !p.Portable || p.ConfigFile != filepath.Join(portable, "config.json") ||
		p.Skills != filepath.Join(portable, "skills") {
		t.Fatalf("portable override = %+v", p)
	}

	at := t.TempDir()
	if err := os.MkdirAll(filepath.Join(at, ".xin-skill-vault"), 0o700); err != nil {
		t.Fatal(err)
	}
	a := ResolveOverride(at)
	if a.Portable || a.ConfigFile != filepath.Join(at, ".xin-skill-vault", "config.json") ||
		a.Skills != filepath.Join(at, ".xin", "skills") {
		t.Fatalf("home override = %+v", a)
	}
}
