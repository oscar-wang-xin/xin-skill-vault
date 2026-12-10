package vault

import (
	"os"
	"testing"

	"xinskillvault/internal/ipc"
)

// 新建提示词：创建与更新是同一个时间。
func TestPromptTimeOnCreate(t *testing.T) {
	svc, _ := newInstallService(t)
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "时间", Category: "测试", Body: "第一版"})
	if err != nil {
		t.Fatal(err)
	}
	if created.CreatedAt == "" || created.UpdatedAt == "" {
		t.Fatalf("times should be set: %+v", created)
	}
	if created.CreatedAt != created.UpdatedAt {
		t.Fatalf("created %s != updated %s", created.CreatedAt, created.UpdatedAt)
	}
}

// 新增版本必须把「更新时间」推到后面，「创建时间」保持不变。
func TestNewVersionBumpsUpdatedAt(t *testing.T) {
	svc, _ := newInstallService(t)
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "时间", Category: "测试", Body: "第一版"})
	if err != nil {
		t.Fatal(err)
	}
	// 制造一个明显早于现在的 created_at，模拟旧数据。
	svc.conn.Exec("UPDATE prompts SET created_at = ? WHERE id = ?", "2020-01-01T00:00:00Z", created.ID)
	svc.conn.Exec("UPDATE prompt_versions SET created_at = ? WHERE prompt_id = ?", "2020-01-01T00:00:00Z", created.ID)

	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "时间", Category: "测试", Body: "第二版", NewVersion: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.CreatedAt != "2020-01-01T00:00:00Z" {
		t.Fatalf("created time should not move, got %s", saved.CreatedAt)
	}
	if saved.UpdatedAt <= "2020-01-01T00:00:00Z" {
		t.Fatalf("updated time should move forward, got %s", saved.UpdatedAt)
	}
	// 新版本的展示时间也应是当下，不是创建时间。
	var newest ipc.PromptVersionDTO
	for _, v := range saved.Versions {
		if v.Tag == "v2" {
			newest = v
		}
	}
	if newest.At <= "2020-01-01T00:00:00Z" {
		t.Fatalf("v2 time should be now, got %s", newest.At)
	}
}

// 覆盖保存也刷新更新时间。
func TestOverwriteBumpsUpdatedAt(t *testing.T) {
	svc, _ := newInstallService(t)
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "时间", Category: "测试", Body: "第一版"})
	if err != nil {
		t.Fatal(err)
	}
	svc.conn.Exec("UPDATE prompt_versions SET created_at = ? WHERE prompt_id = ?", "2020-01-01T00:00:00Z", created.ID)
	svc.conn.Exec("UPDATE prompts SET created_at = ? WHERE id = ?", "2020-01-01T00:00:00Z", created.ID)
	// 把文件里的 updatedAt 也改成旧值
	if _, _, err := svc.writePromptVersion(created.ID, 1, "时间", "测试", nil, "第一版", "2020-01-01T00:00:00Z", "2020-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}

	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "时间", Category: "测试", Body: "第一版改稿", Tag: "v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.UpdatedAt <= "2020-01-01T00:00:00Z" {
		t.Fatalf("overwrite should bump updated time, got %s", saved.UpdatedAt)
	}
	if saved.Versions[0].At <= "2020-01-01T00:00:00Z" {
		t.Fatalf("version time should be now, got %s", saved.Versions[0].At)
	}
}

// 置顶只是标记，不该改变任何一个版本的时间。
func TestPinDoesNotChangeTimes(t *testing.T) {
	svc, _ := newInstallService(t)
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "时间", Category: "测试", Body: "第一版"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "时间", Category: "测试", Body: "第二版", NewVersion: true,
	}); err != nil {
		t.Fatal(err)
	}
	before, err := svc.promptByID(created.ID)
	if err != nil {
		t.Fatal(err)
	}

	after, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: true})
	if err != nil {
		t.Fatal(err)
	}
	if after.UpdatedAt != before.UpdatedAt {
		t.Fatalf("pin should not touch updated time: %s -> %s", before.UpdatedAt, after.UpdatedAt)
	}
	times := map[string]string{}
	for _, v := range before.Versions {
		times[v.Tag] = v.At
	}
	for _, v := range after.Versions {
		if v.At != times[v.Tag] {
			t.Fatalf("pin changed %s time: %s -> %s", v.Tag, times[v.Tag], v.At)
		}
	}
}

// 列表默认按更新时间倒序：刚加过版本的排前面。
func TestListOrdersByUpdatedTime(t *testing.T) {
	svc, _ := newInstallService(t)
	older, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "旧", Category: "测试", Body: "正文"})
	if err != nil {
		t.Fatal(err)
	}
	newer, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "新", Category: "测试", Body: "正文"})
	if err != nil {
		t.Fatal(err)
	}
	// 把其中的「旧」版本时间推到过去
	if _, _, err := svc.writePromptVersion(older.ID, 1, "旧", "测试", nil, "正文", "2020-01-01T00:00:00Z", "2020-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("prompts = %d", len(list))
	}
	if list[0].ID != newer.ID {
		t.Fatalf("newer should come first, got %s", list[0].Title)
	}
}

// 老文件没有 updatedAt 时退回文件 mtime，而不是创建时间。
func TestLegacyFileFallsBackToMtime(t *testing.T) {
	svc, _ := newInstallService(t)
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "旧文件", Category: "测试", Body: "正文"})
	if err != nil {
		t.Fatal(err)
	}
	// 手工写一份只有 createdAt 的老格式文件
	path := created.FilePath
	old := "---\nid: " + created.ID + "\ntitle: 旧文件\ncategory: 测试\nversion: 1\ncreatedAt: 2020-01-01T00:00:00Z\n---\n\n正文\n"
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if list[0].UpdatedAt == "2020-01-01T00:00:00Z" {
		t.Fatalf("legacy file should use mtime, not createdAt: %s", list[0].UpdatedAt)
	}
	if list[0].CreatedAt != "2020-01-01T00:00:00Z" {
		t.Fatalf("created time should stay, got %s", list[0].CreatedAt)
	}
}
