//go:build windows

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestHelperThemesMatchMainThemeCSS 约束浮窗的 10 个主题色值与主程序 base.css 同值：
// 主程序改了主题，这里就会红，提醒把 theme.go 的 helperThemes 一起改。
func TestHelperThemesMatchMainThemeCSS(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "styles", "base.css"))
	if err != nil {
		t.Fatalf("read base.css: %v", err)
	}
	css := string(raw)
	if len(helperThemes) != 10 {
		t.Fatalf("helperThemes = %d, want 10", len(helperThemes))
	}
	seen := map[string]bool{}
	for _, th := range helperThemes {
		if seen[th.id] {
			t.Fatalf("duplicate theme id %q", th.id)
		}
		seen[th.id] = true
		block := themeCSSBlock(t, css, th.id)
		for _, f := range []struct {
			prop string
			got  uint32
		}{
			{"--bg", th.bg},
			{"--accent", th.accent},
			{"--accent-hover", th.accentHover},
			{"--row-selected", th.accentSoft},
		} {
			want := cssHex(t, block, f.prop)
			if f.got != want {
				t.Errorf("%s %s = %06X, base.css = %06X", th.id, f.prop, f.got, want)
			}
		}
		if th.dark != (th.id == "night") {
			t.Errorf("%s dark = %v", th.id, th.dark)
		}
	}
}

func themeCSSBlock(t *testing.T, css, id string) string {
	t.Helper()
	head := `[data-theme="` + id + `"] {`
	i := strings.Index(css, head)
	if i < 0 {
		t.Fatalf("base.css missing %s", head)
	}
	rest := css[i+len(head):]
	j := strings.Index(rest, "}")
	if j < 0 {
		t.Fatalf("base.css: unterminated block for %s", id)
	}
	return rest[:j]
}

func cssHex(t *testing.T, block, prop string) uint32 {
	t.Helper()
	re := regexp.MustCompile(regexp.QuoteMeta(prop) + `:\s*#([0-9a-fA-F]{6})`)
	m := re.FindStringSubmatch(block)
	if m == nil {
		t.Fatalf("base.css: %s not found", prop)
	}
	v, err := strconv.ParseUint(m[1], 16, 32)
	if err != nil {
		t.Fatalf("parse %s: %v", m[1], err)
	}
	return uint32(v)
}

func TestThemeByIDAndFallback(t *testing.T) {
	if _, ok := themeByID("mint"); !ok {
		t.Fatal("themeByID(mint) not found")
	}
	if _, ok := themeByID("nope"); ok {
		t.Fatal("themeByID(nope) should fail")
	}
	// followThemeID 空 / 未知都兜底 mech-gray
	old := mainThemeID
	defer func() { mainThemeID = old }()
	mainThemeID = ""
	if got := followThemeID(); got != "mech-gray" {
		t.Fatalf("followThemeID(empty) = %q", got)
	}
	mainThemeID = "bogus"
	if got := followThemeID(); got != "mech-gray" {
		t.Fatalf("followThemeID(bogus) = %q", got)
	}
	mainThemeID = "mint"
	if got := followThemeID(); got != "mint" {
		t.Fatalf("followThemeID(mint) = %q", got)
	}
}

func TestCardRows(t *testing.T) {
	cases := map[int]int{0: 0, 1: 1, 2: 1, 3: 2, 4: 2, 16: 8}
	for n, want := range cases {
		if got := cardRows(n); got != want {
			t.Errorf("cardRows(%d) = %d, want %d", n, got, want)
		}
	}
}
