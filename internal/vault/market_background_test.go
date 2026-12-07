package vault

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
)

func TestMarketBackgroundConfigDefaultsAndValidation(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	cfg := svc.GetConfig()
	if !cfg.MarketAutoRefresh || cfg.MarketRefreshMinutes != 30 {
		t.Fatalf("market defaults = auto:%v minutes:%d", cfg.MarketAutoRefresh, cfg.MarketRefreshMinutes)
	}
	cfg.MarketAutoRefresh = false
	cfg.MarketRefreshMinutes = 15
	if _, err := svc.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(paths.ConfigFile, paths.Prompts)
	if err != nil {
		t.Fatal(err)
	}
	if got.MarketAutoRefresh || got.MarketRefreshMinutes != 15 {
		t.Fatalf("persisted market config = auto:%v minutes:%d", got.MarketAutoRefresh, got.MarketRefreshMinutes)
	}
	if normalizeMarketRefreshMinutes(1) != 5 || normalizeMarketRefreshMinutes(2000) != 1440 {
		t.Fatal("market refresh minutes should be clamped to 5..1440")
	}
}

func TestRefreshMarketCachesFetchesEnabledSource(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"name":"local","skills":[{"id":"one","slug":"one","name":"One","description":"desc"}]}`)
	}))
	defer server.Close()

	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	source := config.MarketSource{ID: "local", Name: "Local", URL: server.URL, Kind: "json", Enabled: true}
	svc.refreshMarketCaches(context.Background(), []config.MarketSource{source})
	if requests != 1 {
		t.Fatalf("request count = %d, want 1", requests)
	}
	cache, _, ok := loadMarketCache(svc.marketCachePath(source.URL))
	if !ok || len(cache.Items) != 1 || cache.Items[0].Slug != "one" {
		t.Fatalf("cache = %+v, ok=%v", cache, ok)
	}
}

func TestMarketBackgroundLoopRefreshes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"name":"local","skills":[{"id":"one","slug":"one","name":"One"}]}`)
	}))
	defer server.Close()

	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	oldWait := marketBackgroundInitialWait
	marketBackgroundInitialWait = 10 * time.Millisecond
	defer func() { marketBackgroundInitialWait = oldWait }()

	source := config.MarketSource{ID: "local", Name: "Local", URL: server.URL, Kind: "json", Enabled: true}
	svc.cfg.MarketAutoRefresh = true
	svc.cfg.MarketRefreshMinutes = 5
	svc.cfg.MarketSources = []config.MarketSource{source}
	svc.marketBgAllowed = true
	svc.startMarketBackground(true)
	defer svc.stopMarketBackground()

	cachePath := svc.marketCachePath(source.URL)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cache, _, ok := loadMarketCache(cachePath); ok && len(cache.Items) == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("background refresh did not write market cache")
}

// 市场源的同步时间要落盘：此前改的是 configSnapshot 的副本，存的却是
// 未修改的原值，设置页因此一直显示「尚未同步」。
func TestTouchMarketSourcePersistsLastSync(t *testing.T) {
	svc := NewService()
	paths := appdir.At(t.TempDir())
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	svc.cfgMu.Lock()
	svc.cfg.MarketSources = []config.MarketSource{
		{Name: "demo", URL: "https://example.com/list.json", Enabled: true},
	}
	svc.cfgMu.Unlock()

	svc.touchMarketSource("https://example.com/list.json", "2026-12-07T01:00:00Z")

	reloaded, err := config.Load(paths.ConfigFile, paths.Prompts)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.MarketSources) != 1 {
		t.Fatalf("sources = %+v", reloaded.MarketSources)
	}
	if got := reloaded.MarketSources[0].LastSync; got != "2026-12-07T01:00:00Z" {
		t.Fatalf("lastSync = %q, want persisted timestamp", got)
	}
	// 内存里的配置也要一起更新，否则下一次保存会把旧值写回去。
	if got := svc.configSnapshot().MarketSources[0].LastSync; got != "2026-12-07T01:00:00Z" {
		t.Fatalf("in-memory lastSync = %q", got)
	}
}
