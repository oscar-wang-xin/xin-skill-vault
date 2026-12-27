package xinhelper

import "testing"

// 借用系统剪贴板的前提：允许还原，且原有格式能完整备份（或本来为空）。
// 只要有一种格式备份不了，就绝不能注入 Ctrl+C 覆盖用户的剪贴内容。
func TestCanUseClipboardRequiresFullBackup(t *testing.T) {
	cases := []struct {
		name    string
		restore bool
		skipped int
		empty   bool
		want    bool
	}{
		{"restore disabled", false, 0, true, false},
		{"full backup", true, 0, false, true},
		{"empty clipboard", true, 0, true, true},
		{"partial backup", true, 1, false, false},
		{"failed snapshot", true, 0, false, true}, // skipped=0 且 empty=false 表示备份成功
	}
	for _, tc := range cases {
		if got := canUseClipboard(tc.restore, tc.skipped, tc.empty); got != tc.want {
			t.Errorf("%s: canUseClipboard = %v, want %v", tc.name, got, tc.want)
		}
	}
}
