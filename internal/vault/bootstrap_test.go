package vault

import (
	"os"
	"testing"

	"xinskillvault/internal/appdir"
)

func TestSeedBootstrapCache(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := &Service{paths: paths}
	svc.seedBootstrapCache()

	marketPath := svc.marketCachePath(bootstrapMarketSource)
	if info, err := os.Stat(marketPath); err != nil || info.Size() == 0 {
		t.Fatalf("market bootstrap cache missing: %v", err)
	}
	aboutPath := marketAboutCachePath(paths.AppDir)
	if info, err := os.Stat(aboutPath); err != nil || info.Size() == 0 {
		t.Fatalf("about bootstrap cache missing: %v", err)
	}
}

func TestSeedBootstrapCacheKeepsExisting(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := &Service{paths: paths}
	marketPath := svc.marketCachePath(bootstrapMarketSource)
	if err := os.MkdirAll(paths.AppDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.AppDir+"/cache/market", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marketPath, []byte("user-cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc.seedBootstrapCache()
	if got, err := os.ReadFile(marketPath); err != nil || string(got) != "user-cache" {
		t.Fatalf("bootstrap overwrote existing cache: %q, %v", got, err)
	}
}
