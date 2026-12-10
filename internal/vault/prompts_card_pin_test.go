package vault

import (
	"testing"

	"xinskillvault/internal/ipc"
)

// makeTwoPrompts 造两条提示词，返回 ID。
func makeTwoPrompts(t *testing.T, svc *Service) (string, string) {
	t.Helper()
	first, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "第一条", Category: "测试", Body: "正文一"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "第二条", Category: "测试", Body: "正文二"})
	if err != nil {
		t.Fatal(err)
	}
	return first.ID, second.ID
}

// 置顶的卡片排在列表最前。
func TestPinPromptSortsFirst(t *testing.T) {
	svc, _ := newInstallService(t)
	firstID, secondID := makeTwoPrompts(t, svc)

	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: firstID, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("prompts = %d, want 2", len(list))
	}
	if list[0].ID != firstID || !list[0].Pinned {
		t.Fatalf("pinned prompt should be first: %+v", list)
	}
	if list[1].ID != secondID || list[1].Pinned {
		t.Fatalf("second prompt should not be pinned: %+v", list)
	}
}

// 可以多条同时置顶，最后置顶的排最前。
func TestPinPromptAllowsMultiple(t *testing.T) {
	svc, _ := newInstallService(t)
	firstID, secondID := makeTwoPrompts(t, svc)

	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: firstID, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: secondID, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	pinned := []string{}
	for _, p := range list {
		if p.Pinned {
			pinned = append(pinned, p.ID)
		}
	}
	if len(pinned) != 2 {
		t.Fatalf("both prompts should stay pinned, got %v", pinned)
	}
	if list[0].ID != secondID || list[1].ID != firstID {
		t.Fatalf("last pinned should be first: %+v", list)
	}
}

// 重复置顶已在顶部的卡片，会把它重新推到最前。
func TestRepinPromptMovesToFront(t *testing.T) {
	svc, _ := newInstallService(t)
	firstID, secondID := makeTwoPrompts(t, svc)

	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: firstID, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: secondID, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	// 再置顶一次 first，顺序应变为 first → second。
	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: firstID, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if list[0].ID != firstID || list[1].ID != secondID {
		t.Fatalf("re-pinned prompt should move to front: %+v", list)
	}
}

// 取消其中一条置顶，另一条仍在顶部。
func TestUnpinOneKeepsOthers(t *testing.T) {
	svc, _ := newInstallService(t)
	firstID, secondID := makeTwoPrompts(t, svc)

	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: firstID, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: secondID, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: secondID, Pinned: false}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if !list[0].Pinned || list[0].ID != firstID {
		t.Fatalf("first should stay pinned and be first: %+v", list)
	}
	for _, p := range list {
		if p.ID == secondID && p.Pinned {
			t.Fatalf("second should be unpinned: %+v", list)
		}
	}
}

// 取消置顶后回到置顶前的顺序。
func TestUnpinPromptRestoresOrder(t *testing.T) {
	svc, _ := newInstallService(t)
	firstID, _ := makeTwoPrompts(t, svc)

	// 两条提示词可能同一秒创建，排序靠 updated 相同时无法区分先后，
	// 所以跟置顶前的实际顺序比较，而不是假定谁在前。
	before, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	want := make([]string, 0, len(before))
	for _, p := range before {
		want = append(want, p.ID)
	}

	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: firstID, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: firstID, Pinned: false}); err != nil {
		t.Fatal(err)
	}
	after, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(after))
	for _, p := range after {
		if p.Pinned {
			t.Fatalf("nothing should be pinned: %+v", after)
		}
		got = append(got, p.ID)
	}
	if len(got) != len(want) {
		t.Fatalf("prompts = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order after unpin = %v, want %v", got, want)
		}
	}
}

// 置顶不存在的提示词要报错，不留悬空记录。
func TestPinPromptRejectsMissing(t *testing.T) {
	svc, _ := newInstallService(t)
	if _, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "存在", Body: "正文"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PinPrompt(ipc.PinPromptRequest{ID: "p_missing", Pinned: true}); err == nil {
		t.Fatal("missing prompt should be rejected")
	}
}

// 卡片置顶与版本置顶互不影响。
func TestCardPinIndependentFromVersionPin(t *testing.T) {
	svc, _ := newInstallService(t)
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "互不影响", Category: "测试", Body: "第一版"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "互不影响", Category: "测试", Body: "第二版", NewVersion: true,
	}); err != nil {
		t.Fatal(err)
	}
	// 版本置顶 v1
	if _, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	// 卡片也置顶，两者共存
	pinned, err := svc.PinPrompt(ipc.PinPromptRequest{ID: created.ID, Pinned: true})
	if err != nil {
		t.Fatal(err)
	}
	if !pinned.Pinned {
		t.Fatal("card should be pinned")
	}
	if !pinned.Versions[0].Pinned || pinned.Versions[0].Tag != "v1" {
		t.Fatalf("version pin should survive: %+v", pinned.Versions)
	}
}
