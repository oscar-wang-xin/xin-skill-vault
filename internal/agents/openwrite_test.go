package agents

import (
	"os"
	"path/filepath"
	"testing"
)

// writeFile 在测试用临时目录里写一个文件。
func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// 统一目录设置优先：技能目录 = <统一目录>/skills。
func TestOpenWriteSkillsFromUnifiedRoot(t *testing.T) {
	root := t.TempDir()
	unified := filepath.Join(root, "OpenWrite")
	skills := filepath.Join(unified, "skills")
	if err := os.MkdirAll(skills, 0o755); err != nil {
		t.Fatal(err)
	}
	configRoot := filepath.Join(root, "com.openwrite", "OpenWrite")
	prefs := `{"flutter.ow_unified_root":"` + filepath.ToSlash(unified) + `"}`
	writeFile(t, filepath.Join(configRoot, "shared_preferences.json"), prefs)

	t.Setenv("APPDATA", root)
	got := OpenWriteSkillsPath("/nonexistent-home", "/fallback")
	if got != skills {
		t.Fatalf("got %q, want %q", got, skills)
	}
}

// 没有统一目录设置时，退回技能列表里各条路径的父目录。
func TestOpenWriteSkillsFromSkillList(t *testing.T) {
	root := t.TempDir()
	skills := filepath.Join(root, "moved", "skills")
	if err := os.MkdirAll(filepath.Join(skills, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	configRoot := filepath.Join(root, "com.openwrite", "OpenWrite")
	// Flutter 偏好里列表是「JSON 字符串」，需要二次解析。
	inner := `[{"id":"a","directoryPath":"` + filepath.ToSlash(filepath.Join(skills, "alpha")) + `"}]`
	prefs := `{"flutter.skill_list":` + quoteJSON(inner) + `}`
	writeFile(t, filepath.Join(configRoot, "shared_preferences.json"), prefs)

	t.Setenv("APPDATA", root)
	got := OpenWriteSkillsPath("/nonexistent-home", "/fallback")
	if got != skills {
		t.Fatalf("got %q, want %q", got, skills)
	}
}

// 旧版 config.json 里列表是数组，也要能读。
func TestOpenWriteSkillsFromLegacyConfig(t *testing.T) {
	root := t.TempDir()
	skills := filepath.Join(root, "legacy", "skills")
	if err := os.MkdirAll(filepath.Join(skills, "beta"), 0o755); err != nil {
		t.Fatal(err)
	}
	configRoot := filepath.Join(root, "com.openwrite", "OpenWrite")
	body := `{"skillList":[{"directoryPath":"` + filepath.ToSlash(filepath.Join(skills, "beta")) + `"}]}`
	writeFile(t, filepath.Join(configRoot, "config.json"), body)

	t.Setenv("APPDATA", root)
	got := OpenWriteSkillsPath("/nonexistent-home", "/fallback")
	if got != skills {
		t.Fatalf("got %q, want %q", got, skills)
	}
}

// 路径已失效时不能采用，要退回 fallback。
func TestOpenWriteSkillsIgnoresMissingPaths(t *testing.T) {
	root := t.TempDir()
	configRoot := filepath.Join(root, "com.openwrite", "OpenWrite")
	inner := `[{"directoryPath":"` + filepath.ToSlash(filepath.Join(root, "gone", "skills", "x")) + `"}]`
	writeFile(t, filepath.Join(configRoot, "shared_preferences.json"), `{"flutter.skill_list":`+quoteJSON(inner)+`}`)

	t.Setenv("APPDATA", root)
	got := OpenWriteSkillsPath("/nonexistent-home", "/fallback")
	if got != "/fallback" {
		t.Fatalf("got %q, want /fallback", got)
	}
}

// 配置不存在时退回 fallback，不报错。
func TestOpenWriteSkillsFallsBackWithoutConfig(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	got := OpenWriteSkillsPath(root, "/fallback")
	if got != "/fallback" {
		t.Fatalf("got %q, want /fallback", got)
	}
}

// 多条技能分散在不同父目录时，取出现次数最多的那个。
func TestOpenWriteSkillsPicksMajorityParent(t *testing.T) {
	root := t.TempDir()
	main := filepath.Join(root, "main", "skills")
	other := filepath.Join(root, "other", "skills")
	for _, dir := range []string{filepath.Join(main, "a"), filepath.Join(main, "b"), filepath.Join(other, "c")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	toSlash := func(s string) string { return filepath.ToSlash(s) }
	inner := `[` +
		`{"directoryPath":"` + toSlash(filepath.Join(main, "a")) + `"},` +
		`{"directoryPath":"` + toSlash(filepath.Join(main, "b")) + `"},` +
		`{"directoryPath":"` + toSlash(filepath.Join(other, "c")) + `"}]`
	configRoot := filepath.Join(root, "com.openwrite", "OpenWrite")
	writeFile(t, filepath.Join(configRoot, "shared_preferences.json"), `{"flutter.skill_list":`+quoteJSON(inner)+`}`)

	t.Setenv("APPDATA", root)
	got := OpenWriteSkillsPath("/nonexistent-home", "/fallback")
	if got != main {
		t.Fatalf("got %q, want %q", got, main)
	}
}
