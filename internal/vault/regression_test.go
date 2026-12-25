package vault

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func newRegressionService(t *testing.T) (*Service, appdir.Paths) {
	t.Helper()
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.ServiceShutdown() })
	return svc, paths
}

// P0-3：导入目录里的 .md 符号链接不得被跟随读进提示词库。
func TestImportPromptDirSkipsSymlink(t *testing.T) {
	svc, paths := newRegressionService(t)
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside,
		[]byte("---\nid: secret\ntitle: 外部\ncategory: 测试\nversion: 1\n---\n\n外部机密内容\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	incoming := filepath.Join(paths.Home, "incoming")
	if err := os.MkdirAll(incoming, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(incoming, "link.md")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("当前环境无法创建符号链接: %v", err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "normal.md"),
		[]byte("---\ntitle: 正常\n---\n\n正常正文\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := svc.ImportPrompts(ipc.ImportPromptsRequest{Dir: incoming})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 1 || len(res.Failed) != 0 {
		t.Fatalf("unexpected import result: %+v", res)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID == "secret" || strings.Contains(list[0].Body, "外部机密") {
		t.Fatalf("symlink target leaked into prompt library: %+v", list)
	}
}

// P0-3：主程序扫描与解析入口统一拒绝符号链接（与 MCP promptIndex.enumerate 同口径）。
func TestScanAndParsePromptFileSkipSymlink(t *testing.T) {
	svc, paths := newRegressionService(t)
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside,
		[]byte("---\nid: secret\ntitle: 外部\nversion: 1\n---\n\n外部机密\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.Prompts, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(paths.Prompts, "link-v1.md")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("当前环境无法创建符号链接: %v", err)
	}
	if _, err := parsePromptFile(link); err == nil {
		t.Fatal("parsePromptFile should reject symlink")
	}
	files, err := svc.scanPromptFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("scanPromptFiles followed symlink: %+v", files)
	}
}

// P1-1：同批重复 ID 不互相覆盖，同内容无 ID 文件只导入一次。
func TestImportPromptsDeduplicatesWithinSameBatch(t *testing.T) {
	svc, paths := newRegressionService(t)
	incoming := filepath.Join(paths.Home, "incoming")
	if err := os.MkdirAll(incoming, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"a-draft-v1.md": "---\nid: draft\ntitle: 第一份\nversion: 1\n---\n\n正文一\n",
		"b-draft-v1.md": "---\nid: draft\ntitle: 第二份\nversion: 1\n---\n\n正文二\n",
		"c-noid.md":     "---\ntitle: 同内容\nversion: 1\n---\n\n相同正文\n",
		"d-noid.md":     "---\ntitle: 同内容\nversion: 1\n---\n\n相同正文\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(incoming, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	res, err := svc.ImportPrompts(ipc.ImportPromptsRequest{Dir: incoming})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 3 || res.Renamed != 1 || res.Skipped != 1 {
		t.Fatalf("unexpected dedup result: %+v", res)
	}
	list, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("want 3 distinct prompts, got %d: %+v", len(list), list)
	}
	bodies := map[string]bool{}
	for _, p := range list {
		bodies[p.Body] = true
	}
	for _, want := range []string{"正文一", "正文二", "相同正文"} {
		if !bodies[want] {
			t.Fatalf("missing body %q in %+v", want, list)
		}
	}
}

// R-01：githubDefaultBranch 经过统一 apiGate，额度耗尽后不再发请求。
func TestGithubDefaultBranchRespectsAPIGate(t *testing.T) {
	paths := withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
		w.WriteHeader(http.StatusForbidden)
	})
	if _, err := githubDefaultBranch("owner/repo"); err == nil {
		t.Fatal("expected error on 403")
	}
	if _, err := githubDefaultBranch("owner/repo"); err == nil {
		t.Fatal("expected apiGate blocked error")
	}
	if len(*paths) != 1 {
		t.Fatalf("apiGate did not stop second request: %v", *paths)
	}
}

// R-01：update.go 的 releases 请求经过统一 apiGate。
func TestCheckUpdateReleasesRespectsAPIGate(t *testing.T) {
	paths := withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
		w.WriteHeader(http.StatusForbidden)
	})
	endpoint := githubAPIBase + "/repos/owner/repo/releases/latest"
	svc := &Service{}
	if _, err := svc.checkUpdateAt(context.Background(), endpoint); err == nil {
		t.Fatal("expected error on 403")
	}
	if _, err := svc.checkUpdateAt(context.Background(), endpoint); err == nil {
		t.Fatal("expected apiGate blocked error")
	}
	if _, err := svc.checkManifestAt(context.Background(), endpoint); err == nil {
		t.Fatal("expected apiGate blocked error on manifest source")
	}
	if len(*paths) != 1 {
		t.Fatalf("apiGate did not stop extra requests: %v", *paths)
	}
}

// R-02：空 repo/path 不再拼出 /repos//contents/... 非法 URL，也不发任何请求。
func TestRepoPathExistsRejectsEmptyRepoWithoutRequest(t *testing.T) {
	paths := withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for _, args := range [][2]string{{"", "skills/a"}, {"owner/repo", ""}, {"  ", "skills/a"}} {
		ok, err := repoPathExists(args[0], args[1], "main")
		if ok || err == nil {
			t.Fatalf("empty repo/path (%q, %q) should fail, got ok=%v err=%v", args[0], args[1], ok, err)
		}
	}
	if len(*paths) != 0 {
		t.Fatalf("invalid URL was requested: %v", *paths)
	}
}
