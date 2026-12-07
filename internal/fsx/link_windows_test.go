//go:build windows

package fsx

import "testing"

func TestUnsafeForCmd(t *testing.T) {
	cases := map[string]bool{
		`C:\Users\me\.claude\skills\demo`: false,
		`C:\Users\me\技能库\demo`:            false,
		`C:\Users\me\a b\demo`:            false,
		`C:\Users\me\a&calc\demo`:         true,
		`C:\Users\me\a|b\demo`:            true,
		`C:\Users\me\a>b\demo`:            true,
		`C:\Users\me\a<b\demo`:            true,
		`C:\Users\me\a^b\demo`:            true,
		`C:\Users\me\a%b%\demo`:           true,
		"C:\\Users\\me\\a\nb\\demo":       true,
		`C:\Users\me\"quoted"\demo`:       true,
		"":                                true,
	}
	for path, want := range cases {
		if got := unsafeForCmd(path); got != want {
			t.Fatalf("unsafeForCmd(%q) = %v, want %v", path, got, want)
		}
	}
}

// 含元字符时必须在调用 mklink 之前就拒绝，而不是让 cmd 去解释。
func TestLinkDirRejectsUnsafePath(t *testing.T) {
	err := linkDir(`C:\src\a&b`, `C:\dst\demo`, "junction")
	if err == nil {
		t.Fatal("expected refusal for path with cmd metacharacters")
	}
	if !containsText(err.Error(), "characters that cmd would interpret") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func containsText(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}
