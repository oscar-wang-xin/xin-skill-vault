//go:build windows

package xinhelper

import (
	"testing"

	"golang.org/x/sys/windows"
)

func clipboardSeqForTest() uint32 {
	r, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetClipboardSequenceNumber").Call()
	return uint32(r)
}

// UIA 读选区是纯只读操作：既不改变剪贴板序列号，也不改变剪贴板文本。
// 这条回归测试防止未来再把「模拟 Ctrl+C / 备份还原」引回划词链路。
func TestSelectedTextDoesNotTouchClipboard(t *testing.T) {
	beforeSeq := clipboardSeqForTest()
	beforeText := GetClipboardText()

	_ = SelectedText()

	if afterSeq := clipboardSeqForTest(); afterSeq != beforeSeq {
		t.Fatalf("SelectedText changed clipboard sequence: %d -> %d", beforeSeq, afterSeq)
	}
	if afterText := GetClipboardText(); afterText != beforeText {
		t.Fatal("SelectedText changed clipboard text")
	}
}
