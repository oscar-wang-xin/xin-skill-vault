package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

// promptByID 现在只扫这条提示词所在的分类目录：结果必须与列表一致，
// 包括手工新增 / 删除的版本文件，而且不能动到别的提示词的索引。
func TestPromptByIDScansOnlyItsOwnDirectory(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	keep, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "别的提示词", Category: "办公", Body: "内容"})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "周报", Category: "办公", Body: "第一版"})
	if err != nil {
		t.Fatal(err)
	}

	// 手工在同一分类目录里加一个 v2（不走 Service，索引里还没有它）。
	dir := filepath.Dir(mine.FilePath)
	v2 := filepath.Join(dir, mine.ID+"-v2.md")
	body := "---\nid: " + mine.ID + "\ntitle: 周报\ncategory: 办公\nversion: 2\n---\n\n第二版\n"
	if err := os.WriteFile(v2, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := svc.promptByID(mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 || len(got.Versions) != 2 {
		t.Fatalf("应看到磁盘上的两个版本：%+v", got)
	}
	if got.Body != "第二版" {
		t.Fatalf("展示版本应是版本号最大的那个：%q", got.Body)
	}

	// 局部同步要写进索引，但不能把别的提示词的版本行删掉。
	var mineVersions, keepVersions int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ?", mine.ID).Scan(&mineVersions); err != nil {
		t.Fatal(err)
	}
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ?", keep.ID).Scan(&keepVersions); err != nil {
		t.Fatal(err)
	}
	if mineVersions != 2 {
		t.Fatalf("这条提示词应同步出 2 个版本，得到 %d", mineVersions)
	}
	if keepVersions != 1 {
		t.Fatalf("别的提示词索引被误删：%d", keepVersions)
	}

	// 删掉 v1 文件后，局部同步要把过期版本行清掉。
	if err := os.Remove(mine.FilePath); err != nil {
		t.Fatal(err)
	}
	got, err = svc.promptByID(mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Versions) != 1 || got.Version != 2 {
		t.Fatalf("应只剩 v2：%+v", got)
	}
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ?", mine.ID).Scan(&mineVersions); err != nil {
		t.Fatal(err)
	}
	if mineVersions != 1 {
		t.Fatalf("过期版本行应被清掉，得到 %d", mineVersions)
	}
}

// 索引里查不到这个 ID 时退回整份扫描：文件是手工放进去的也能拿到。
func TestPromptByIDFallsBackToFullScan(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	dir := filepath.Join(svc.promptRoot(), "手工")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "---\nid: manual_1\ntitle: 手写\ncategory: 手工\nversion: 1\n---\n\n手写正文\n"
	if err := os.WriteFile(filepath.Join(dir, "manual_1-v1.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := svc.promptByID("manual_1")
	if err != nil {
		t.Fatalf("退回整份扫描时应能找到：%v", err)
	}
	if got.Title != "手写" || got.Body != "手写正文" {
		t.Fatalf("promptByID = %+v", got)
	}

	if _, err := svc.promptByID("nope"); err == nil {
		t.Fatal("不存在的 ID 应报 NotFound")
	}
}

// 置顶标记要跟着单条查询一起返回（它存在独立表里）。
func TestPromptByIDCarriesPin(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "置顶", Category: "办公", Body: "内容"})
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := svc.PinPrompt(ipc.PinPromptRequest{ID: created.ID, Pinned: true})
	if err != nil {
		t.Fatal(err)
	}
	if !pinned.Pinned || pinned.PinnedAt == "" {
		t.Fatalf("置顶状态丢了：%+v", pinned)
	}
	again, err := svc.promptByID(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Pinned || again.PinnedAt != pinned.PinnedAt {
		t.Fatalf("单条查询要带上置顶时间：%+v", again)
	}
}
