package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/ipc"
)

func TestUnderAnyRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sessions")
	cases := []struct {
		name      string
		path      string
		allowSelf bool
		want      bool
	}{
		{"file inside", filepath.Join(root, "p", "a.jsonl"), false, true},
		{"root itself rejected for delete", root, false, false},
		{"root itself allowed for reveal", root, true, true},
		{"sibling", filepath.Join(filepath.Dir(root), "other"), false, false},
		{"parent escape", filepath.Join(root, "..", "escape"), false, false},
	}
	for _, c := range cases {
		if got := underAnyRoot(c.path, []string{root}, c.allowSelf); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRevealSessionPathRejectsOutsidePaths(t *testing.T) {
	svc := NewService()
	outside := t.TempDir() // 临时目录不在任何会话或清理规则下
	if err := svc.RevealSessionPath(ipc.RevealPathRequest{Path: outside}); err == nil {
		t.Fatal("expected RevealSessionPath to refuse a path outside every root")
	}
	if err := svc.RevealSessionPath(ipc.RevealPathRequest{Path: "relative/path"}); err == nil {
		t.Fatal("expected RevealSessionPath to refuse a relative path")
	}
}

func TestDeleteSessionsRejectsOutsidePaths(t *testing.T) {
	svc := NewService()
	outside := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteSessions(ipc.SessionDeleteRequest{Paths: []string{outside}}); err == nil {
		t.Fatal("expected DeleteSessions to refuse a path outside the session roots")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("the outside file must be untouched: %v", err)
	}
}

// TestServiceSessionsLive exercises the real directories. Opt-in because CI
// machines do not have them.
func TestServiceSessionsLive(t *testing.T) {
	if os.Getenv("XSV_LIVE_TEST") == "" {
		t.Skip("set XSV_LIVE_TEST=1 to scan the real session directories")
	}
	svc := NewService()

	rep, err := svc.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	t.Logf("sessions=%d totalSize=%d missing=%v", len(rep.Sessions), rep.TotalSize, rep.Missing)
	if len(rep.Sessions) == 0 {
		t.Fatal("expected at least one session")
	}

	cl, err := svc.ScanCleanup()
	if err != nil {
		t.Fatalf("ScanCleanup: %v", err)
	}
	t.Logf("cleanup items=%d reclaim=%d total=%d missing=%v", len(cl.Items), cl.Reclaim, cl.Total, cl.Missing)
	if len(cl.Items) == 0 {
		t.Fatal("expected at least one cleanup item on this machine")
	}
	if len(cl.Infos) == 0 {
		t.Fatal("expected at least one read-only entry (sessions or database)")
	}
	blocked := 0
	for _, i := range cl.Infos {
		t.Logf("info: %s size=%d path=%s", i.Label, i.Size, i.Path)
	}
	for _, it := range cl.Items {
		if it.Blocked != "" {
			blocked++
			t.Logf("blocked: %s by %s", it.Label, it.Blocked)
		}
	}
	t.Logf("blocked items=%d", blocked)

	hit, err := svc.SearchSessions(ipc.SessionSearchRequest{Query: "合同", Limit: 50})
	if err != nil {
		t.Fatalf("SearchSessions: %v", err)
	}
	t.Logf("hits=%d files=%d scanned=%d took=%dms", len(hit.Hits), hit.Files, hit.Scanned, hit.TookMS)
	if len(hit.Hits) == 0 {
		t.Fatal("expected the word 合同 to appear")
	}
}
