package errmsg

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

func useLang(t *testing.T, lang string) {
	t.Helper()
	prev := English()
	SetLanguage(lang)
	t.Cleanup(func() {
		if prev {
			SetLanguage("en")
		} else {
			SetLanguage("zh-CN")
		}
	})
}

func TestTranslateLanguageGate(t *testing.T) {
	for _, lang := range []string{"zh-CN", "en-US", "EN", " en ", ""} {
		useLang(t, lang)
		SetLanguage(lang)
		if got := Translate("技能库还没初始化"); got != "技能库还没初始化" {
			t.Fatalf("lang %q should stay Chinese, got %q", lang, got)
		}
	}
	useLang(t, "en")
	SetLanguage("en")
	if got := Translate("技能库还没初始化"); got != "vault is not initialized" {
		t.Fatalf("en translation: got %q", got)
	}
}

func TestTranslatePreservesPlaceholdersAndNesting(t *testing.T) {
	useLang(t, "en")
	SetLanguage("en")
	cases := []struct {
		in   string
		want string
	}{
		{"E_IO: 扫描提示词目录失败: %w", "E_IO: failed to scan prompts directory: %w"},
		{"E_NOT_FOUND: 提示词 %q 不存在", "E_NOT_FOUND: prompt %q does not exist"},
		{"E_UNKNOWN_TOOL: 未知工具 %q", "E_UNKNOWN_TOOL: unknown tool %q"},
		{"E_WRITE_DISABLED: MCP 写工具已关闭，请在应用「设置 → MCP」或 config.json 里打开 mcpAllowWrite",
			"E_WRITE_DISABLED: MCP write tools are disabled; enable mcpAllowWrite in Settings → MCP or config.json"},
		{"E_IO: 读取项目失败: open C:\\Users\\demo\\config.json: no such file", "E_IO: failed to read project: open C:\\Users\\demo\\config.json: no such file"},
	}
	for _, c := range cases {
		if got := Translate(c.in); got != c.want {
			t.Fatalf("Translate(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := Translate("plain English error"); got != "plain English error" {
		t.Fatalf("ASCII passthrough: %q", got)
	}
}

// 源码扫描兜底：所有 Go 错误构造里的中文文案都必须有英文对应，
// 否则英文界面会漏出中文。新增中文错误但忘记补词典时，这条测试会失败。
func TestAllChineseErrorTemplatesTranslated(t *testing.T) {
	useLang(t, "en")
	SetLanguage("en")
	pat := regexp.MustCompile("(?:fmt\\.Errorf|errors\\.New|ipc\\.NewError|ipc\\.Wrap|ipc\\.NewErrorf)\\s*\\([^\\n]*?[\"\x60]([^\"\x60]*[\\x{4e00}-\\x{9fff}][^\"\x60]*)[\"\x60]")
	root := ".."
	count := 0
	var missing []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "errmsg" && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			for _, m := range pat.FindAllStringSubmatch(line, -1) {
				count++
				out := Translate(m[1])
				if strings.ContainsFunc(out, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
					missing = append(missing, path+": "+m[1]+" => "+out)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("no Chinese error templates scanned")
	}
	if len(missing) > 0 {
		limit := len(missing)
		if limit > 20 {
			limit = 20
		}
		t.Fatalf("%d/%d templates still contain Chinese:\n%s", len(missing), count, strings.Join(missing[:limit], "\n"))
	}
}
