package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

func mkdirs(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func claudeLikeSource(home string) Source {
	return Source{
		ID:            "tool",
		Root:          filepath.Join(home, ".tool", "sessions"),
		Pattern:       "*.jsonl",
		Depth:         2,
		EnvVar:        "XSV_TEST_HOME",
		EnvSub:        "sessions",
		SiblingPrefix: ".tool",
		Marker:        "sessions",
	}
}

func TestRootsPrefersEnvVar(t *testing.T) {
	home := t.TempDir()
	envRoot := t.TempDir()
	t.Setenv("XSV_TEST_HOME", envRoot)
	mkdirs(t, filepath.Join(home, ".tool", "sessions"))

	got := rootsIn(home, claudeLikeSource(home))
	want := filepath.Join(envRoot, "sessions")
	if len(got) == 0 || got[0] != want {
		t.Fatalf("first root = %v, want %q", got, want)
	}
}

func TestRootsIgnoresRelativeEnvValue(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XSV_TEST_HOME", "relative/dir")
	mkdirs(t, filepath.Join(home, ".tool", "sessions"))

	got := rootsIn(home, claudeLikeSource(home))
	for _, p := range got {
		if p == "relative/dir/sessions" || p == filepath.Join("relative/dir", "sessions") {
			t.Fatalf("relative env value must be ignored, got %v", got)
		}
	}
	if len(got) != 1 || got[0] != filepath.Join(home, ".tool", "sessions") {
		t.Fatalf("roots = %v", got)
	}
}

func TestRootsFindsSiblingAccounts(t *testing.T) {
	home := t.TempDir()
	mkdirs(t,
		filepath.Join(home, ".tool", "sessions"),
		filepath.Join(home, ".tool-work", "sessions"),
		// 再下一层：~/.tool-profiles/work/sessions
		filepath.Join(home, ".tool-profiles", "work", "sessions"),
		// 有同名目录但没有 marker，不能算
		filepath.Join(home, ".toolhost"),
	)
	// 同名文件也不能算
	if err := os.WriteFile(filepath.Join(home, ".tool.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := rootsIn(home, claudeLikeSource(home))
	want := map[string]bool{
		filepath.Join(home, ".tool", "sessions"):                  true,
		filepath.Join(home, ".tool-work", "sessions"):             true,
		filepath.Join(home, ".tool-profiles", "work", "sessions"): true,
	}
	if len(got) != len(want) {
		t.Fatalf("got %d roots %v, want %d", len(got), got, len(want))
	}
	for _, p := range got {
		if !want[p] {
			t.Errorf("unexpected root %q", p)
		}
	}
}

func TestRootsDeduplicates(t *testing.T) {
	home := t.TempDir()
	// 默认目录同时也是同族扫描的结果：只能出现一次。
	mkdirs(t, filepath.Join(home, ".tool", "sessions"))

	got := rootsIn(home, claudeLikeSource(home))
	if len(got) != 1 {
		t.Fatalf("expected one deduplicated root, got %v", got)
	}
}

// roots 报告「可能的位置」，目录是否存在交给 Scan 判断，
// 所以声明的主目录即使不存在也会被返回。
func TestRootsKeepsDeclaredRootEvenWhenMissing(t *testing.T) {
	home := t.TempDir()
	src := Source{ID: "x", Root: filepath.Join(home, ".tool", "sessions"), SiblingPrefix: ".tool", Marker: "sessions"}
	got := rootsIn(home, src)
	if len(got) != 1 || got[0] != filepath.Join(home, ".tool", "sessions") {
		t.Fatalf("roots = %v", got)
	}
}
