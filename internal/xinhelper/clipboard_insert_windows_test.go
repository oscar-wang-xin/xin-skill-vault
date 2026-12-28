//go:build windows

package xinhelper

import (
	"os"
	"testing"
)

// GDI 句柄类格式必须被识别为不可按字节备份的附加格式。
func TestIsGDIFormat(t *testing.T) {
	cases := []struct {
		format uint32
		want   bool
	}{
		{2, true},      // CF_BITMAP
		{14, true},     // CF_ENHMETAFILE
		{0x0080, true}, // CF_OWNERDISPLAY
		{0x0300, true}, // CF_GDIOBJFIRST
		{13, false},    // CF_UNICODETEXT
		{0x10, false},  // CF_DIBV5
		{0xC0A7, false},
	}
	for _, tc := range cases {
		if got := isGDIFormat(tc.format); got != tc.want {
			t.Errorf("isGDIFormat(0x%X) = %v, want %v", tc.format, got, tc.want)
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

// 真机剪贴板借用/还原往返验证；默认跳过，避免测试改动用户剪贴板。
func TestBorrowAndRestoreClipboard(t *testing.T) {
	if os.Getenv("XSV_CLIPBOARD_ROUNDTRIP") == "" {
		t.Skip("set XSV_CLIPBOARD_ROUNDTRIP=1 to run on a real desktop")
	}
	before := GetClipboardText()
	const payload = "XSV-INSERT-ROUNDTRIP-😀"
	backup, ours, err := borrowClipboard(payload)
	if err != nil {
		t.Fatalf("borrowClipboard: %v", err)
	}
	if got := GetClipboardText(); got != payload {
		t.Fatalf("clipboard text = %q, want %q", got, payload)
	}
	if err := restoreIfUnchanged(backup, ours); err != nil {
		t.Fatalf("restoreIfUnchanged: %v", err)
	}
	if clipboardSeq() == ours {
		t.Fatal("clipboard sequence unchanged after restore; restore was skipped")
	}
	if got := GetClipboardText(); got != before {
		t.Fatalf("restored clipboard = %q, want %q", got, before)
	}
}

// CF_OWNERDISPLAY 由源窗口按需绘制，无法复制，必须拒绝借用。
func TestCopyGDIHandleUnsupported(t *testing.T) {
	if h, ok := copyGDIHandle(0x0080, 1); ok || h != 0 {
		t.Fatalf("CF_OWNERDISPLAY should not be copyable, got handle=0x%X ok=%v", h, ok)
	}
}
