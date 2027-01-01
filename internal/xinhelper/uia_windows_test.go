//go:build windows

package xinhelper

import (
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func clipboardSeqForTest() uint32 {
	r, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetClipboardSequenceNumber").Call()
	return uint32(r)
}

// UIA 读选区是纯只读操作：既不改变剪贴板序列号，也不改变剪贴板文本。
// 这条回归测试防止未来再把「模拟 Ctrl+C / 备份还原」引回划词链路。
//
// UIA 需要交互式桌面：在没有桌面的环境（如 CI runner）里 SelectedText 的 COM 调用
// 可能一直不返回。这里放到 goroutine 里等，超时就跳过，避免整包测试挂到 10 分钟超时。
func TestSelectedTextDoesNotTouchClipboard(t *testing.T) {
	beforeSeq := clipboardSeqForTest()
	beforeText := GetClipboardText()

	done := make(chan struct{})
	go func() {
		_ = SelectedText()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Skip("SelectedText 20 秒内没有返回（当前环境可能没有交互式桌面），跳过")
	}

	if afterSeq := clipboardSeqForTest(); afterSeq != beforeSeq {
		t.Fatalf("SelectedText changed clipboard sequence: %d -> %d", beforeSeq, afterSeq)
	}
	if afterText := GetClipboardText(); afterText != beforeText {
		t.Fatal("SelectedText changed clipboard text")
	}
}
