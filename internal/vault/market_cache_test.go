package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"xinskillvault/internal/ipc"
	"xinskillvault/internal/market"
)

func TestMarketCacheFreshnessAndStaleFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	cache := marketCache{FetchedAt: "2026-01-01T00:00:00Z", Source: "test", Items: []market.Item{{ID: "one", Name: "One"}}}
	raw, _ := json.Marshal(cache)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-7 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, ok := readMarketCache(path); ok {
		t.Fatal("cache older than 6h should not be fresh")
	}
	if _, ok := readMarketCacheStale(path); !ok {
		t.Fatal("cache should still be available for stale fallback")
	}
}

func TestMarketResultDoesNotCapAt500(t *testing.T) {
	items := make([]market.Item, 600)
	for i := range items {
		items[i] = market.Item{ID: "id", Name: "Skill", Slug: "skill"}
	}
	s := &Service{marketAbout: map[string]marketAboutCacheEntry{}}
	result := s.toMarketResult(marketCache{Source: "test", Items: items}, ipc.MarketListRequest{Limit: 0})
	if len(result.Items) != 600 {
		t.Fatalf("market result should not cap at 500, got %d", len(result.Items))
	}
}

// 列表接口不返回简介，详情抓过一次后必须由缓存回填，否则前端每次都要重抓。
func TestMarketResultMergesCachedDetails(t *testing.T) {
	items := []market.Item{
		{ID: "a", Name: "alpha", Slug: "alpha", Homepage: "https://skills.sh/a/b/alpha"},
		{ID: "b", Name: "beta", Slug: "beta", Homepage: "https://skills.sh/a/b/beta"},
		{ID: "c", Name: "gamma", Slug: "gamma", Homepage: "https://skills.sh/a/b/gamma"},
	}
	s := &Service{marketAbout: map[string]marketAboutCacheEntry{
		"https://skills.sh/a/b/alpha": {Description: "缓存里的简介", Installs: 1200, Stars: 34},
	}}
	result := s.toMarketResult(marketCache{Source: "test", Items: items}, ipc.MarketListRequest{Limit: 0})

	if len(result.Items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(result.Items))
	}
	if got := result.Items[0].Description; got != "缓存里的简介" {
		t.Fatalf("cached description not merged: %q", got)
	}
	if got := result.Items[0].Installs; got != 1200 {
		t.Fatalf("cached installs not merged: %d", got)
	}
	if got := result.Items[0].Stars; got != 34 {
		t.Fatalf("cached stars not merged: %d", got)
	}
	// 未命中缓存的条目保持索引里的原值。
	if got := result.Items[1].Description; got != "" {
		t.Fatalf("unexpected description for uncached item: %q", got)
	}
}

// 索引自带简介时不能被缓存覆盖。
func TestMarketResultKeepsIndexDescription(t *testing.T) {
	items := []market.Item{
		{ID: "a", Name: "alpha", Slug: "alpha", Description: "索引里的简介", Homepage: "https://skills.sh/a/b/alpha"},
	}
	s := &Service{marketAbout: map[string]marketAboutCacheEntry{
		"https://skills.sh/a/b/alpha": {Description: "缓存里的简介", Installs: 5},
	}}
	result := s.toMarketResult(marketCache{Source: "test", Items: items}, ipc.MarketListRequest{Limit: 0})
	if got := result.Items[0].Description; got != "索引里的简介" {
		t.Fatalf("index description should win, got %q", got)
	}
	if got := result.Items[0].Installs; got != 5 {
		t.Fatalf("installs should fall back to cache, got %d", got)
	}
}

// 搜索要能命中缓存补进来的简介，否则搜简介里的词会漏结果。
func TestMarketResultSearchesMergedDescription(t *testing.T) {
	items := []market.Item{
		{ID: "a", Name: "alpha", Slug: "alpha", Homepage: "https://skills.sh/a/b/alpha"},
		{ID: "b", Name: "beta", Slug: "beta", Homepage: "https://skills.sh/a/b/beta"},
	}
	s := &Service{marketAbout: map[string]marketAboutCacheEntry{
		"https://skills.sh/a/b/alpha": {Description: "浏览器自动化"},
	}}
	result := s.toMarketResult(marketCache{Source: "test", Items: items}, ipc.MarketListRequest{Query: "浏览器"})
	if len(result.Items) != 1 || result.Items[0].ID != "a" {
		t.Fatalf("query should match merged description, got %+v", result.Items)
	}
}

// 列表在锁外遍历详情缓存快照，快照必须是副本，避免与详情抓取并发写 map 崩溃。
func TestMarketAboutSnapshotReturnsCopy(t *testing.T) {
	const url = "https://skills.sh/a/b/alpha"
	s := &Service{marketAbout: map[string]marketAboutCacheEntry{
		url: {Description: "alpha", At: 1},
	}}
	snap := s.marketAboutSnapshot()
	snap[url] = marketAboutCacheEntry{Description: "mutated"}
	snap["https://skills.sh/a/b/new"] = marketAboutCacheEntry{Description: "new"}
	if s.marketAbout[url].Description != "alpha" {
		t.Fatal("snapshot mutation leaked into internal cache")
	}
	if _, ok := s.marketAbout["https://skills.sh/a/b/new"]; ok {
		t.Fatal("snapshot insertion leaked into internal cache")
	}
}
