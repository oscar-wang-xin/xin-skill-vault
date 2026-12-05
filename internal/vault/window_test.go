package vault

import "testing"

// 前端上报的弹窗状态要能被关闭钩子读到；默认应为 false。
func TestModalOpenTracksFrontendReport(t *testing.T) {
	svc := NewService()
	if svc.ModalOpen() {
		t.Fatal("a fresh service should report no open modal")
	}

	svc.ReportModal(true)
	if !svc.ModalOpen() {
		t.Fatal("modal state should be true after the frontend reports an open dialog")
	}

	svc.ReportModal(false)
	if svc.ModalOpen() {
		t.Fatal("modal state should clear once every dialog closes")
	}
}

// 退出标记与弹窗状态互不影响：正在退出时不该被弹窗再拦一次。
func TestQuittingIsIndependentOfModal(t *testing.T) {
	svc := NewService()
	svc.ReportModal(true)
	svc.quitting.Store(true)

	if !svc.Quitting() {
		t.Fatal("quitting flag should be set")
	}
	if !svc.ModalOpen() {
		t.Fatal("modal flag should stay as reported")
	}
}
