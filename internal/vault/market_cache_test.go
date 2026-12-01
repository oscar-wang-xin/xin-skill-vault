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
	result := toMarketResult(marketCache{Source: "test", Items: items}, ipc.MarketListRequest{Limit: 0})
	if len(result.Items) != 600 {
		t.Fatalf("market result should not cap at 500, got %d", len(result.Items))
	}
}
