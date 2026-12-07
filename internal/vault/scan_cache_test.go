package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
)

func TestAgentScanCacheRoundTrip(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	dir := filepath.Join(home, "agent", "alpha")
	writeSkill(t, dir, "alpha", "alpha")

	meta, err := fsx.ReadSkill(dir)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Fingerprint == "" || meta.Hash == "" {
		t.Fatal("read skill must produce fingerprint and hash")
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	svc.saveAgentScanCache([]fsx.SkillRead{{Dir: dir, Meta: meta}})
	lookup := svc.agentScanCacheLookup()
	if lookup == nil {
		t.Fatal("lookup must be available")
	}
	fingerprint, hash := lookup(dir)
	if fingerprint != meta.Fingerprint || hash != meta.Hash {
		t.Fatalf("cache = %q/%q, want %q/%q", fingerprint, hash, meta.Fingerprint, meta.Hash)
	}

	if fingerprint, hash := lookup(filepath.Join(home, "missing")); fingerprint != "" || hash != "" {
		t.Fatalf("unknown dir must miss, got %q/%q", fingerprint, hash)
	}

	// 读取失败的目录不写入缓存，避免把坏状态固化成命中。
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	svc.saveAgentScanCache([]fsx.SkillRead{{Dir: dir, Err: fsx.ErrNoSkillFile}})
	if fingerprint, hash := lookup(dir); fingerprint != meta.Fingerprint || hash != meta.Hash {
		t.Fatalf("failed read must not overwrite cache, got %q/%q", fingerprint, hash)
	}
}
