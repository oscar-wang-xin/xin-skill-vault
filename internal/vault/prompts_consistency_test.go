package vault

import (
	"fmt"
	"os"
	"testing"

	"xinskillvault/internal/ipc"
)

// versionFiles 返回某条提示词各版本的绝对路径，key 是 tag（v1/v2/...）。
//
// ListPrompts 的 DTO 不带文件路径，测试里直接读磁盘扫描结果。
func versionFiles(t *testing.T, svc *Service, id string) map[string]string {
	t.Helper()
	files, err := svc.scanPromptFiles()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, v := range files[id] {
		out[fmt.Sprintf("v%d", v.Version)] = v.FilePath
	}
	return out
}

// 手工删掉一个版本文件后，索引里的残留记录要被清掉，
// 否则「至少留一个版本」的判断会数到已经不存在的文件。
func TestSyncPromptIndexPrunesDeletedFiles(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	files := versionFiles(t, svc, created.ID)
	if len(files) != 3 {
		t.Fatalf("前置条件不成立：%v", files)
	}
	if err := os.Remove(files["v2"]); err != nil {
		t.Fatal(err)
	}

	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || len(list[0].Versions) != 2 {
		t.Fatalf("期望剩 2 个版本，得到 %+v", list)
	}
	var indexed int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ?", created.ID).Scan(&indexed); err != nil {
		t.Fatal(err)
	}
	if indexed != 2 {
		t.Fatalf("索引应剩 2 行，得到 %d", indexed)
	}
}

// 索引里残留的版本行不能让「最后一个真实版本」被删掉。
func TestDeletePromptVersionCountsDiskFiles(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	files := versionFiles(t, svc, created.ID)
	if len(files) != 3 {
		t.Fatalf("前置条件不成立：%v", files)
	}
	// 手工删掉 v1、v2，只留 v3。索引里三条记录都还在 ——
	// DeletePromptVersion 不做索引修剪，这正是要防的残留场景。
	for _, tag := range []string{"v1", "v2"} {
		if err := os.Remove(files[tag]); err != nil {
			t.Fatal(err)
		}
	}
	var indexed int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ?", created.ID).Scan(&indexed); err != nil {
		t.Fatal(err)
	}
	if indexed != 3 {
		t.Fatalf("前置条件：索引应仍有 3 行，得到 %d", indexed)
	}

	// 磁盘上只剩 v3，删它必须被拒绝，且文件不消失。
	if _, err := svc.DeletePromptVersion(ipc.DeletePromptVersionRequest{PromptID: created.ID, Tag: "v3"}); err == nil {
		t.Fatal("删最后一个真实版本应被拒绝")
	}
	if _, err := os.Stat(files["v3"]); err != nil {
		t.Fatalf("被拒绝后文件不应消失：%v", err)
	}
}

// 版本文件全没了以后，提示词行也要随扫描清掉，不留空壳。
func TestSyncPromptIndexDropsEmptyPrompt(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	for _, path := range versionFiles(t, svc, created.ID) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("期望列表为空，得到 %+v", list)
	}
	var prompts, versions int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM prompts WHERE id = ?", created.ID).Scan(&prompts); err != nil {
		t.Fatal(err)
	}
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ?", created.ID).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	if prompts != 0 || versions != 0 {
		t.Fatalf("索引应清空，得到 prompts=%d versions=%d", prompts, versions)
	}
}

// 置顶旧版本后，不带 Tag 的保存要写进置顶的那个版本，
// 而不是版本号最大的那个。
func TestUpdatePromptDefaultTagUsesDisplayedVersion(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	if _, err := svc.PinPromptVersion(ipc.PinPromptVersionRequest{PromptID: created.ID, Tag: "v1", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	// 不带 Tag 保存：应落到 v1。
	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "置顶测试", Category: "测试", Body: "改的是置顶版",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range saved.Versions {
		switch v.Tag {
		case "v1":
			if v.Body != "改的是置顶版" {
				t.Fatalf("v1 内容应为新正文，得到 %q", v.Body)
			}
		case "v3":
			if v.Body == "改的是置顶版" {
				t.Fatal("不该写进 v3")
			}
		}
	}
}
