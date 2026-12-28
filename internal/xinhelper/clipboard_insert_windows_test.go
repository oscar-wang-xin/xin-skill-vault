//go:build windows

package xinhelper

import "testing"

// 插入路径的硬闸门：只有能完整还原剪贴板时才允许短暂借用。
func TestCanUseClipboardGate(t *testing.T) {
	cases := []struct {
		name    string
		skipped int
		empty   bool
		want    bool
	}{
		{"all formats backed up", 0, false, true},
		{"empty clipboard", 0, true, true},
		{"partial backup rejected", 1, false, false},
		{"snapshot failed rejected", 5, false, false},
	}
	for _, tc := range cases {
		if got := canUseClipboard(tc.skipped, tc.empty); got != tc.want {
			t.Errorf("%s: canUseClipboard(%d, %v) = %v, want %v", tc.name, tc.skipped, tc.empty, got, tc.want)
		}
	}
}

// 空文本必须直接返回，绝不打开或改写剪贴板。
func TestInsertEmptyTextDoesNotTouchClipboard(t *testing.T) {
	before := clipboardSeq()
	if err := InsertText("", true); err != nil {
		t.Fatal(err)
	}
	if after := clipboardSeq(); after != before {
		t.Fatalf("InsertText(\"\") changed clipboard sequence: %d -> %d", before, after)
	}
}
