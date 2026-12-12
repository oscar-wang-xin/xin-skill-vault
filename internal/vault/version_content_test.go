package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

// versionFixture 造一个技能行与两个快照。
func versionFixture(t *testing.T) (*Service, string) {
	t.Helper()
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.ServiceShutdown() })

	dir := filepath.Join(paths.Skills, "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: demo\ndescription: 当前\n---\n当前正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.conn.Exec(
		`INSERT INTO skills (id, slug, name, description, source, enabled, path, size_bytes, file_count, created_at, updated_at)
		 VALUES ('sk_demo', 'demo', 'demo', '当前', 'manual', 1, ?, 10, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		dir,
	); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"20260101-000000", "20260102-000000"} {
		snap := filepath.Join(paths.AppDir, "snapshots", "demo", version)
		if err := os.MkdirAll(snap, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: demo\n---\n这是 " + version + " 的正文\n"
		if err := os.WriteFile(filepath.Join(snap, "SKILL.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return svc, paths.Skills
}

func TestGetSkillVersionContent(t *testing.T) {
	svc, _ := versionFixture(t)

	got, err := svc.GetSkillVersionContent(ipc.SkillVersionContentRequest{SkillID: "sk_demo", VersionID: "20260101-000000"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "20260101-000000" {
		t.Fatalf("版本号不对：%q", got.Version)
	}
	if !strings.Contains(got.Content, "20260101-000000 的正文") {
		t.Fatalf("内容不对：%q", got.Content)
	}
	if got.Slug != "demo" {
		t.Fatalf("slug 不对：%q", got.Slug)
	}
}

func TestGetSkillVersionContentRejectsTraversal(t *testing.T) {
	svc, _ := versionFixture(t)
	for _, bad := range []string{"..", ".", "../x", "a/b", `a\b`, "  "} {
		_, err := svc.GetSkillVersionContent(ipc.SkillVersionContentRequest{SkillID: "sk_demo", VersionID: bad})
		if err == nil {
			t.Fatalf("非法版本 id %q 应被拒绝", bad)
		}
		appErr, ok := err.(*ipc.AppError)
		if !ok {
			t.Fatalf("非法 id %q：应为 AppError，得到 %T", bad, err)
		}
		if appErr.Code != ipc.CodeInvalidArg {
			t.Fatalf("非法 id %q：code = %q，期望 %q", bad, appErr.Code, ipc.CodeInvalidArg)
		}
	}
}

func TestGetSkillVersionContentMissing(t *testing.T) {
	svc, _ := versionFixture(t)
	_, err := svc.GetSkillVersionContent(ipc.SkillVersionContentRequest{SkillID: "sk_demo", VersionID: "20990101-000000"})
	assertCode(t, err, ipc.CodeNotFound, "不存在的快照")
	_, err = svc.GetSkillVersionContent(ipc.SkillVersionContentRequest{SkillID: "sk_gone", VersionID: "20260101-000000"})
	assertCode(t, err, ipc.CodeNotFound, "技能不存在")
}

func TestListSkillVersionsSortsNewestFirst(t *testing.T) {
	svc, _ := versionFixture(t)
	// 让两个快照的修改时间有先后。
	base := filepath.Join(svc.paths.AppDir, "snapshots", "demo")
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(filepath.Join(base, "20260101-000000", "SKILL.md"), old, old); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListSkillVersions("sk_demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("应有 2 个快照，得到 %d", len(list))
	}
	if list[0].ID != "20260102-000000" {
		t.Fatalf("应按时间倒序，首条是 %q", list[0].ID)
	}
}

// assertCode 断言错误是 AppError 且码正是期望值。
func assertCode(t *testing.T, err error, code string, what string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s：应报错，得到 nil", what)
	}
	appErr, ok := err.(*ipc.AppError)
	if !ok {
		t.Fatalf("%s：应为 AppError，得到 %T", what, err)
	}
	if appErr.Code != code {
		t.Fatalf("%s：code = %q，期望 %q", what, appErr.Code, code)
	}
}
