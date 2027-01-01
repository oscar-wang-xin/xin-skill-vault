//go:build windows

package fsx

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalPath(t *testing.T) {
	dir := t.TempDir()

	// \\?\ 前缀会被去掉，.. 会被 Clean。
	got := CanonicalPath(`\\?\` + dir + `\sub\..`)
	if !strings.EqualFold(got, CanonicalPath(dir)) {
		t.Fatalf("canonical = %q, want %q", got, CanonicalPath(dir))
	}

	// 幂等。
	if a, b := CanonicalPath(dir), CanonicalPath(CanonicalPath(dir)); !strings.EqualFold(a, b) {
		t.Fatalf("not idempotent: %q vs %q", a, b)
	}

	// 不存在的深层路径：从最深的已存在祖先展开，再把剩余部分接回来。
	deep := filepath.Join(dir, "missing", "deeper")
	if got := CanonicalPath(deep); !strings.HasSuffix(strings.ToLower(got), `\missing\deeper`) {
		t.Fatalf("canonical of missing path = %q", got)
	}

	if got := CanonicalPath("   "); got != "" {
		t.Fatalf("blank = %q", got)
	}
}

// 模拟 8.3 短名：C:\Users\RUNNER~1 ↔ C:\Users\runneradmin。
func TestCanonicalPathExpandsShortName(t *testing.T) {
	orig := getLongPathName
	defer func() { getLongPathName = orig }()
	getLongPathName = func(p string) (string, bool) {
		if strings.EqualFold(p, `C:\Users\RUNNER~1`) {
			return `C:\Users\runneradmin`, true
		}
		return "", false
	}
	// 存在的短名目录：直接展开。
	if got := CanonicalPath(`c:\users\runner~1`); got != `C:\Users\runneradmin` {
		t.Fatalf("got %q", got)
	}
	// 短名下面的深层路径：GetLongPathName 失败时从最深的已存在祖先展开，再接回剩余部分。
	if got := CanonicalPath(`C:\Users\RUNNER~1\AppData\Local\Temp\x`); got != `C:\Users\runneradmin\AppData\Local\Temp\x` {
		t.Fatalf("deep got %q", got)
	}
}

// \?\UNC\server\share 是 UNC 路径的长路径写法：去掉前缀后要还原成 \server\share。
// expandShortPath 换成桩（返回 false），避免对假服务器名做网络解析。
func TestCanonicalPathUNCPrefix(t *testing.T) {
	orig := getLongPathName
	defer func() { getLongPathName = orig }()
	getLongPathName = func(string) (string, bool) { return "", false }

	if got := CanonicalPath(`\\?\UNC\server\share\dir\sub\..`); got != `\\server\share\dir` {
		t.Fatalf("got %q", got)
	}
	if got := CanonicalPath(`\\?\UNC\server\share`); got != `\\server\share` {
		t.Fatalf("got %q", got)
	}
}
