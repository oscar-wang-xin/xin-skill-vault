package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func nowSeconds() int64 { return time.Now().Unix() }

// withGitHubStub 把 GitHub 接口指到本地桩，返回收到的请求路径以便断言。
//
// 记录请求路径要加锁：拉取是并发的，无锁 append 会让测试自己先出数据竞争。
func withGitHubStub(t *testing.T, handler http.HandlerFunc) *[]string {
	t.Helper()
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.RequestURI())
		mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	old := githubAPIBase
	githubAPIBase = srv.URL
	t.Cleanup(func() { githubAPIBase = old })
	return &paths
}

func TestNormalizeRepo(t *testing.T) {
	cases := map[string]string{
		"owner/repo":                        "owner/repo",
		"https://github.com/owner/repo":     "owner/repo",
		"https://github.com/owner/repo/":    "owner/repo",
		"https://github.com/owner/repo.git": "owner/repo",
		"github.com/owner/repo":             "owner/repo",
		"  owner/repo  ":                    "owner/repo",
		"":                                  "",
		"owner":                             "",
		"a/b/c":                             "",
	}
	for raw, want := range cases {
		if got := normalizeRepo(raw); got != want {
			t.Fatalf("normalizeRepo(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestUpstreamKeyDistinguishesPath(t *testing.T) {
	a := upstreamKey("owner/repo", "skills/a", "main")
	b := upstreamKey("owner/repo", "skills/b", "main")
	if a == b {
		t.Fatal("different directories must not share a cache key")
	}
	if upstreamKey("owner/repo", "skills/a", "") != upstreamKey("owner/repo", "skills/a", "HEAD") {
		t.Fatal("empty ref should normalize to HEAD")
	}
}

func TestFirstCommitLine(t *testing.T) {
	cases := map[string]string{
		"feat: add skill\n\nbody text": "feat: add skill",
		"  spaced  \n":                 "spaced",
		"single line":                  "single line",
	}
	for raw, want := range cases {
		if got := firstCommitLine(raw); got != want {
			t.Fatalf("firstCommitLine(%q) = %q, want %q", raw, got, want)
		}
	}
	long := firstCommitLine(string(make([]byte, 0)) + "x" + string(make([]byte, 200)))
	if len([]rune(long)) > 121 {
		t.Fatalf("long message should be truncated, got %d runes", len([]rune(long)))
	}
}

// 缓存命中时不再访问网络。
func TestCheckMarketUpdatesUsesCache(t *testing.T) {
	paths := withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("should not reach GitHub when the cache is warm")
	})
	s := &Service{marketUpstream: map[string]upstreamCommit{
		upstreamKey("owner/repo", "skills/a", "HEAD"): {
			SHA: "newsha", Date: "2026-12-04T10:00:00Z", Message: "feat: x", Fetched: nowSeconds(),
		},
	}}
	result, err := s.CheckMarketUpdates(ipc.MarketUpdateRequest{
		Repos: []ipc.MarketUpdateRepo{
			{Slug: "a", Repo: "owner/repo", Path: "skills/a", Commit: "oldsha"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(*paths) != 0 {
		t.Fatalf("unexpected GitHub calls: %v", *paths)
	}
	item := result.Items[0]
	if !item.HasUpdate {
		t.Fatal("commit differs, should report an update")
	}
	if item.Commit != "newsha" || item.Message != "feat: x" {
		t.Fatalf("unexpected dto: %+v", item)
	}
	if item.URL == "" {
		t.Fatal("compare URL should be filled when both commits are known")
	}
}

// 同一个 SHA 不应误报。
func TestCheckMarketUpdatesSameCommitIsCurrent(t *testing.T) {
	withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("cache should be used")
	})
	s := &Service{marketUpstream: map[string]upstreamCommit{
		upstreamKey("owner/repo", "skills/a", "HEAD"): {SHA: "same", Fetched: nowSeconds()},
	}}
	result, _ := s.CheckMarketUpdates(ipc.MarketUpdateRequest{
		Repos: []ipc.MarketUpdateRepo{{Slug: "a", Repo: "owner/repo", Path: "skills/a", Commit: "same"}},
	})
	if result.Items[0].HasUpdate {
		t.Fatal("identical commits must not report an update")
	}
}

// 关键差异：只查目录，请求必须带 path 参数。
func TestFetchUpstreamCommitSendsPath(t *testing.T) {
	paths := withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"sha": "abc123",
			"commit": map[string]any{
				"message":   "feat: add browser skill\n\nlong body",
				"committer": map[string]any{"date": "2026-12-04T04:58:31Z"},
			},
		}})
	})
	entry := fetchUpstreamCommit(&http.Client{Timeout: 5 * time.Second}, "owner/repo", "skills/browser", "main")
	if entry.Missing {
		t.Fatal("expected a commit")
	}
	if entry.SHA != "abc123" {
		t.Fatalf("unexpected sha %q", entry.SHA)
	}
	if entry.Message != "feat: add browser skill" {
		t.Fatalf("message should be the first line, got %q", entry.Message)
	}
	if len(*paths) != 1 {
		t.Fatalf("expected one request, got %v", *paths)
	}
	got := (*paths)[0]
	if !strings.Contains(got, "path=skills%2Fbrowser") ||
		!strings.Contains(got, "sha=main") ||
		!strings.Contains(got, "per_page=1") {
		t.Fatalf("request must scope to the directory: %s", got)
	}
}

// 404 视为目录不存在，标记 unavailable 而不是有更新。
func TestFetchUpstreamCommitMissing(t *testing.T) {
	withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	entry := fetchUpstreamCommit(&http.Client{Timeout: 5 * time.Second}, "owner/repo", "skills/gone", "")
	if !entry.Missing {
		t.Fatal("404 should be recorded as missing")
	}
}

func TestCheckMarketUpdatesMarksMissing(t *testing.T) {
	withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	s := &Service{marketUpstream: map[string]upstreamCommit{}}
	result, _ := s.CheckMarketUpdates(ipc.MarketUpdateRequest{
		Repos: []ipc.MarketUpdateRepo{{Slug: "a", Repo: "owner/repo", Path: "skills/gone", Commit: "x"}},
	})
	if !result.Items[0].Unavailable {
		t.Fatal("missing repo should be flagged unavailable")
	}
	if result.Items[0].HasUpdate {
		t.Fatal("missing repo must not claim an update")
	}
}

func TestCheckMarketUpdatesRejectsBadRepo(t *testing.T) {
	s := &Service{marketUpstream: map[string]upstreamCommit{}}
	result, _ := s.CheckMarketUpdates(ipc.MarketUpdateRequest{
		Repos: []ipc.MarketUpdateRepo{{Slug: "a", Repo: "not a repo"}},
	})
	if !result.Items[0].Unavailable {
		t.Fatal("unparseable repo should be unavailable")
	}
}

func TestCheckMarketUpdatesEmpty(t *testing.T) {
	s := &Service{marketUpstream: map[string]upstreamCommit{}}
	result, err := s.CheckMarketUpdates(ipc.MarketUpdateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 0 {
		t.Fatalf("expected empty result, got %d", len(result.Items))
	}
}

// 同一个 (repo,path,ref) 在一次请求里只查一次。
func TestCheckMarketUpdatesDeduplicates(t *testing.T) {
	calls := 0
	withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"sha":    "dup",
			"commit": map[string]any{"message": "m", "committer": map[string]any{"date": "2026-12-04T00:00:00Z"}},
		}})
	})
	s := &Service{marketUpstream: map[string]upstreamCommit{}}
	_, _ = s.CheckMarketUpdates(ipc.MarketUpdateRequest{
		Repos: []ipc.MarketUpdateRepo{
			{Slug: "a", Repo: "owner/repo", Path: "skills/a", Commit: "old"},
			{Slug: "b", Repo: "owner/repo", Path: "skills/a", Commit: "old"},
		},
	})
	if calls != 1 {
		t.Fatalf("same directory should be asked once, got %d calls", calls)
	}
}

// 两次并发的检查更新会同时写同一个缓存 map：必须靠同一把锁收敛，
// 否则 Go 运行时会直接 fatal（concurrent map writes，recover 接不住）。
func TestCheckMarketUpdatesConcurrentWritesAreSerialized(t *testing.T) {
	withGitHubStub(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"sha":    r.URL.Query().Get("path"),
			"commit": map[string]any{"message": "m", "committer": map[string]any{"date": "2026-12-04T00:00:00Z"}},
		}})
	})
	appDir := t.TempDir()
	s := &Service{paths: appdir.Paths{AppDir: appDir}, marketUpstream: map[string]upstreamCommit{}}

	const rounds = 8
	done := make(chan struct{}, rounds)
	for i := 0; i < rounds; i++ {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			repo := ipc.MarketUpdateRepo{
				Slug:   fmt.Sprintf("s%d", i),
				Repo:   "owner/repo",
				Path:   fmt.Sprintf("skills/%d", i),
				Commit: "old",
			}
			// 每一轮都同时带上别人的路径，让两次调用重叠写同一批 key。
			_, _ = s.CheckMarketUpdates(ipc.MarketUpdateRequest{
				Repos: []ipc.MarketUpdateRepo{repo, {Slug: "shared", Repo: "owner/repo", Path: "skills/shared"}},
			})
		}(i)
	}
	for i := 0; i < rounds; i++ {
		<-done
	}

	s.marketMu.Lock()
	got := len(s.marketUpstream)
	s.marketMu.Unlock()
	if got != rounds+1 {
		t.Fatalf("cache should hold every fetched key (%d), got %d", rounds+1, got)
	}
	// 落盘的缓存必须是完整 JSON：固定临时名时并发写会截断它。
	raw, err := os.ReadFile(marketRepoCachePath(appDir))
	if err != nil {
		t.Fatal(err)
	}
	var cache upstreamCache
	if err := json.Unmarshal(raw, &cache); err != nil {
		t.Fatalf("cache file is not valid JSON: %v", err)
	}
	if len(cache.At) != got {
		t.Fatalf("persisted %d entries, want %d", len(cache.At), got)
	}
}

// 落盘用唯一临时文件，且不留 .tmp 残骸。
func TestSaveUpstreamCacheUsesUniqueTempFiles(t *testing.T) {
	dir := t.TempDir()
	entries := map[string]upstreamCommit{"k": {SHA: "abc", Fetched: 1}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			saveUpstreamCache(dir, entries)
		}()
	}
	wg.Wait()
	raw, err := os.ReadFile(marketRepoCachePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	var cache upstreamCache
	if err := json.Unmarshal(raw, &cache); err != nil {
		t.Fatalf("cache file is not valid JSON: %v", err)
	}
	if cache.At["k"].SHA != "abc" {
		t.Fatalf("cache = %+v", cache.At)
	}
	leftovers, err := os.ReadDir(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range leftovers {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("temp file left behind: %s", entry.Name())
		}
	}
}

func TestZipWrapperName(t *testing.T) {
	cases := []struct{ repo, branch, want string }{
		{"vercel-labs/skills", "main", "skills-main"},
		{"owner/my.repo", "master", "my.repo-master"},
		{"", "main", ""},
		{"owner/repo", "", ""},
	}
	for _, tc := range cases {
		if got := zipWrapperName(tc.repo, tc.branch); got != tc.want {
			t.Fatalf("zipWrapperName(%q,%q) = %q, want %q", tc.repo, tc.branch, got, tc.want)
		}
	}
}

func TestRepoRelativePath(t *testing.T) {
	cases := []struct{ name, root, dir, wrapper, want string }{
		// codeload 按分支下载：顶层是 <repo>-<branch>
		{"branch wrapper", "/tmp/x/repo", "/tmp/x/repo/skills-main/skills/find-skills", "skills-main", "skills/find-skills"},
		// codeload 按提交下载：顶层是 <repo>-<sha>
		{"sha wrapper", "/tmp/x/repo", "/tmp/x/repo/skills-773fb2c/skills/a", "skills-773fb2c", "skills/a"},
		// 顶层与预期不符时不剥，避免把真实目录当成包装层
		{"unexpected top kept", "/tmp/x/repo", "/tmp/x/repo/vendor/skills/a", "skills-main", "vendor/skills/a"},
		// 仓库里真有个叫 skills 的目录，且它就是第一层
		{"skills dir is real", "/tmp/x/repo", "/tmp/x/repo/skills/a", "repo-main", "skills/a"},
		{"root itself", "/tmp/x/repo", "/tmp/x/repo", "skills-main", ""},
	}
	for _, tc := range cases {
		if got := repoRelativePath(tc.root, tc.dir, tc.wrapper); got != tc.want {
			t.Fatalf("%s: repoRelativePath(%q,%q,%q) = %q, want %q",
				tc.name, tc.root, tc.dir, tc.wrapper, got, tc.want)
		}
	}
}

// 没有应用目录时不落盘，否则会在工作目录里建出 cache/。
func TestSaveUpstreamCacheWithoutAppDir(t *testing.T) {
	before, _ := os.Stat("cache")
	if before != nil {
		t.Skip("cache/ already exists in working dir")
	}
	saveUpstreamCache("", map[string]upstreamCommit{"k": {SHA: "s"}})
	if _, err := os.Stat("cache"); err == nil {
		os.RemoveAll("cache")
		t.Fatal("saveUpstreamCache must not create cache/ when appDir is empty")
	}
}

func TestUpstreamCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	entries := map[string]upstreamCommit{
		"owner/repo\x00skills/a\x00HEAD": {SHA: "abc", Date: "2026-12-04T00:00:00Z", Fetched: 100},
	}
	saveUpstreamCache(dir, entries)
	loaded := loadUpstreamCache(dir)
	if len(loaded) != 1 || loaded["owner/repo\x00skills/a\x00HEAD"].SHA != "abc" {
		t.Fatalf("cache did not round-trip: %+v", loaded)
	}
}

// 上游删掉技能目录时能被识别出来。
func TestRepoPathExists(t *testing.T) {
	withGitHubStub(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/contents/skills/gone") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	if ok, _ := repoPathExists("owner/repo", "skills/present", "main"); !ok {
		t.Fatal("existing path should be reported present")
	}
	ok, err := repoPathExists("owner/repo", "skills/gone", "main")
	if ok || !errors.Is(err, errRepoGone) {
		t.Fatalf("deleted path should report errRepoGone, got ok=%v err=%v", ok, err)
	}
	// 没有 repo/path 时不做判断，避免误伤本地技能
	if ok, _ := repoPathExists("", "skills/a", "main"); !ok {
		t.Fatal("empty repo should be treated as present")
	}
}

// backfillService 起一个带真实库的服务，回填需要写库。
func backfillService(t *testing.T) *Service {
	t.Helper()
	svc := NewService()
	if err := svc.startupAt(appdir.At(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.ServiceShutdown() })
	return svc
}

func seedSkill(t *testing.T, svc *Service, id, slug, source, url string) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := svc.conn.Exec(`INSERT INTO skills (id, slug, name, source, source_url, path, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, slug, slug, source, url, "C:/tmp/"+slug, now, now); err != nil {
		t.Fatal(err)
	}
}

// 回填只为能推出仓库的技能写库；站点技能跳过，不猜路径。
func TestBackfillUpstream(t *testing.T) {
	withGitHubStub(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"sha":    "sha-" + r.URL.Query().Get("path"),
			"commit": map[string]any{"message": "m", "committer": map[string]any{"date": "2026-12-04T00:00:00Z"}},
		}})
	})
	svc := backfillService(t)
	seedSkill(t, svc, "sk_a", "repo-skill", "market", "https://skills.sh/owner/repo/research")
	seedSkill(t, svc, "sk_b", "site-skill", "market", "https://skills.sh/site/example.com/ui-taste")
	seedSkill(t, svc, "sk_c", "gh-skill", "market", "https://github.com/owner2/repo2")
	seedSkill(t, svc, "sk_d", "manual-skill", "manual", "")

	result, err := svc.BackfillUpstream()
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 3 {
		t.Fatalf("total = %d, want 3", result.Total)
	}
	if result.Updated != 2 {
		t.Fatalf("updated = %d, want 2", result.Updated)
	}
	if len(result.Skipped) != 1 || result.Skipped[0] != "site-skill" {
		t.Fatalf("skipped = %v, want [site-skill]", result.Skipped)
	}

	var repo, path, commit string
	if err := svc.conn.QueryRow(
		"SELECT source_repo, source_path, source_commit FROM skills WHERE id = 'sk_a'",
	).Scan(&repo, &path, &commit); err != nil {
		t.Fatal(err)
	}
	if repo != "owner/repo" || path != "research" || commit != "sha-research" {
		t.Fatalf("bad backfill: repo=%q path=%q commit=%q", repo, path, commit)
	}

	// 站点技能不应被写入任何上游信息。
	if err := svc.conn.QueryRow(
		"SELECT COALESCE(source_repo,''), COALESCE(source_path,'') FROM skills WHERE id = 'sk_b'",
	).Scan(&repo, &path); err != nil {
		t.Fatal(err)
	}
	if repo != "" || path != "" {
		t.Fatalf("site skill must stay untouched, got repo=%q path=%q", repo, path)
	}
}

// 重复回填结果一致。
func TestBackfillUpstreamIsIdempotent(t *testing.T) {
	withGitHubStub(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"sha":    "same",
			"commit": map[string]any{"message": "m", "committer": map[string]any{"date": "2026-12-04T00:00:00Z"}},
		}})
	})
	svc := backfillService(t)
	seedSkill(t, svc, "sk_x", "x", "market", "https://skills.sh/o/r/x")

	first, _ := svc.BackfillUpstream()
	second, _ := svc.BackfillUpstream()
	if first.Updated != 1 || second.Updated != 1 {
		t.Fatalf("both runs should update once: %d, %d", first.Updated, second.Updated)
	}
	var commit string
	if err := svc.conn.QueryRow("SELECT source_commit FROM skills WHERE id='sk_x'").Scan(&commit); err != nil {
		t.Fatal(err)
	}
	if commit != "same" {
		t.Fatalf("commit = %q, want same", commit)
	}
}

// 启动时的回填只探测缺提交号的记录，已经补过的技能不再重复请求。
func TestBackfillMissingSkipsFilledRows(t *testing.T) {
	paths := withGitHubStub(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"sha":    "sha-" + r.URL.Query().Get("path"),
			"commit": map[string]any{"message": "m", "committer": map[string]any{"date": "2026-12-04T00:00:00Z"}},
		}})
	})
	svc := backfillService(t)
	seedSkill(t, svc, "sk_done", "done", "market", "https://skills.sh/o/r/done")
	seedSkill(t, svc, "sk_todo", "todo", "market", "https://skills.sh/o/r/todo")
	if _, err := svc.conn.Exec("UPDATE skills SET source_commit = 'known' WHERE id = 'sk_done'"); err != nil {
		t.Fatal(err)
	}

	result, err := svc.backfillMissingUpstream()
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || result.Updated != 1 {
		t.Fatalf("total = %d, updated = %d, want 1/1", result.Total, result.Updated)
	}
	if len(*paths) != 1 {
		t.Fatalf("requests = %v, want only the pending skill", *paths)
	}
	var commit string
	if err := svc.conn.QueryRow("SELECT source_commit FROM skills WHERE id = 'sk_done'").Scan(&commit); err != nil {
		t.Fatal(err)
	}
	if commit != "known" {
		t.Fatalf("filled commit was overwritten: %q", commit)
	}
}

func TestParseUpstreamURL(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		repo string
		path string
		site bool
	}{
		{"skills.sh repo skill", "https://skills.sh/mattpocock/skills/research", "mattpocock/skills", "research", false},
		{"skills.sh nested path", "https://skills.sh/vercel-labs/skills/skills/find-skills", "vercel-labs/skills", "skills/find-skills", false},
		{"skills.sh site skill", "https://skills.sh/site/uizze.sh/ui-taste", "", "", true},
		{"github whole repo", "https://github.com/Oldcircle/geo-sleuth", "Oldcircle/geo-sleuth", "", false},
		{"github tree path", "https://github.com/o/r/tree/main/skills/a", "o/r", "skills/a", false},
		{"github with .git", "https://github.com/o/r.git", "o/r", "", false},
		{"unknown host", "https://example.com/whatever", "", "", true},
		{"empty", "", "", "", true},
		{"not a url", "just-a-string", "", "", true},
	}
	for _, tc := range cases {
		got := parseUpstreamURL(tc.raw)
		if got.Repo != tc.repo || got.Path != tc.path || got.Site != tc.site {
			t.Fatalf("%s: parseUpstreamURL(%q) = {%q,%q,site=%v}, want {%q,%q,site=%v}",
				tc.name, tc.raw, got.Repo, got.Path, got.Site, tc.repo, tc.path, tc.site)
		}
	}
}
