package vault

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/market"
)

const recommendFixture = `{
  "schemaVersion": 1,
  "version": "2026-12-04",
  "updatedAt": "2026-12-04T08:00:00Z",
  "title": "本期精选",
  "description": "编辑挑选的常用技能",
  "skills": [
    {"name": "skill-vetter", "title": "技能安全审查", "summary": "安装前检查权限",
     "reason": "第三方技能先过一遍", "tags": ["安全"], "url": "https://example.com/vetter.zip",
     "version": "1.0.0", "updatedAt": "2026-12-01"},
    {"name": "brand-visual-review", "title": "品牌视觉审查", "summary": "配色与字体一致性",
     "reason": "出图前先审一遍", "tags": ["设计"], "homepage": "https://example.com/brand",
     "updatedAt": "2026-11-20"}
  ]
}`

func newRecommendServer(t *testing.T, hits *int) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			*hits++
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(recommendFixture))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestGetRecommendationsDownloadsAndCaches(t *testing.T) {
	hits := 0
	server := newRecommendServer(t, &hits)
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	svc.cfg.RecommendURL = server.URL + "/recommend.json"

	feed, err := svc.GetRecommendations(ipc.MarketListRequest{})
	if err != nil {
		t.Fatalf("GetRecommendations() error = %v", err)
	}
	if feed.Version != "2026-12-04" || feed.Title != "本期精选" {
		t.Fatalf("feed meta = %+v", feed)
	}
	if len(feed.Skills) != 2 {
		t.Fatalf("skills = %d, want 2", len(feed.Skills))
	}
	if feed.Skills[0].Title != "技能安全审查" || feed.Skills[0].URL == "" {
		t.Fatalf("first skill = %+v", feed.Skills[0])
	}
	if hits != 1 {
		t.Fatalf("server hits = %d, want 1", hits)
	}

	// 缓存文件应写在应用数据目录下。
	cachePath := filepath.Join(paths.AppDir, "recommend.json")
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("cache file missing: %v", err)
	}

	// 第二次读取应命中缓存，不再请求网络。
	again, err := svc.GetRecommendations(ipc.MarketListRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !again.FromCache {
		t.Fatal("expected second read to come from cache")
	}
	if hits != 1 {
		t.Fatalf("cache should skip network, hits = %d", hits)
	}

	// 强制刷新会重新下载。
	if _, err := svc.GetRecommendations(ipc.MarketListRequest{Refresh: true}); err != nil {
		t.Fatal(err)
	}
	if hits != 2 {
		t.Fatalf("refresh hits = %d, want 2", hits)
	}
}

func TestGetRecommendationsFallsBackToCache(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	// 先写一份来自旧地址的缓存，再把地址换成一个打不通的服务。
	cache := recommendCache{
		Feed: marketFeedForTest(),
		// 缓存记录的是旧地址，地址变化后应当重新拉取。
		Source:    "https://old.example.com/recommend.json",
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := writeRecommendCache(svc.recommendCachePath(), cache); err != nil {
		t.Fatal(err)
	}
	svc.cfg.RecommendURL = "https://old.example.com/recommend.json"

	fresh := cache
	fresh.Source = svc.cfg.RecommendURL
	if err := writeRecommendCache(svc.recommendCachePath(), fresh); err != nil {
		t.Fatal(err)
	}
	// 让缓存过期，这样读取时会尝试网络；网络失败后应回退到缓存。
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(svc.recommendCachePath(), old, old); err != nil {
		t.Fatal(err)
	}

	feed, err := svc.GetRecommendations(ipc.MarketListRequest{})
	if err != nil {
		t.Fatalf("expected cache fallback, got error %v", err)
	}
	if !feed.FromCache || !feed.Stale {
		t.Fatalf("feed = %+v, want cached+stale", feed)
	}
	if feed.Error == "" {
		t.Fatal("expected download error to be reported")
	}
	if len(feed.Skills) == 0 {
		t.Fatal("expected cached skills to be returned")
	}
}

func TestGetRecommendationsRequiresSource(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	if _, err := svc.GetRecommendations(ipc.MarketListRequest{}); err == nil {
		t.Fatal("expected error when no recommend URL is configured")
	}
}

func TestRecommendationsMarkInstalled(t *testing.T) {
	server := newRecommendServer(t, nil)
	paths := appdir.At(t.TempDir())
	writeSkill(t, filepath.Join(paths.Skills, "skill-vetter"), "skill-vetter", "技能安全审查")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	svc.cfg.RecommendURL = server.URL + "/recommend.json"

	feed, err := svc.GetRecommendations(ipc.MarketListRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var vetter ipc.RecommendSkillDTO
	for _, item := range feed.Skills {
		if item.Name == "skill-vetter" {
			vetter = item
		}
	}
	if vetter.InstalledID == "" {
		t.Fatalf("expected installed marker, got %+v", vetter)
	}
	if !strings.HasPrefix(vetter.InstalledID, "sk_") {
		t.Fatalf("installed id = %q", vetter.InstalledID)
	}
}

// marketFeedForTest 构造一份最小可用的推荐清单，避免测试里重复写 JSON。
func marketFeedForTest() market.RecommendFeed {
	return market.RecommendFeed{
		SchemaVersion: 1,
		Version:       "2026-12-01",
		UpdatedAt:     "2026-12-01T00:00:00Z",
		Title:         "旧缓存",
		Skills: []market.RecommendSkill{
			{Name: "cached-skill", Title: "缓存技能", URL: "https://example.com/cached.zip"},
		},
	}
}
