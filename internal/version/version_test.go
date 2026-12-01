package version

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// 版本号必须同时存在于 Go、前端和安装包配置中；本测试防止发布时只改一处。
func TestVersionFilesStayInSync(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate version test")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	read := func(rel string) string {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(raw)
	}
	assertContains := func(rel, needle string) {
		if !strings.Contains(read(rel), needle) {
			t.Fatalf("%s does not contain %q", rel, needle)
		}
	}
	needle := `AppVersion = "` + AppVersion + `"`
	assertContains("internal/version/version.go", needle)
	assertContains("build/config.yml", `version: "`+AppVersion+`"`)
	assertContains("frontend/src/lib/app-meta.ts", `version: "`+AppVersion+`"`)
}
