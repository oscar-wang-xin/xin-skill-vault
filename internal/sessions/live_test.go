package sessions

import (
	"os"
	"testing"
	"time"
)

// TestLiveScanAndSearch runs against the real session directories. It is
// opt-in because CI machines have none of them.
func TestLiveScanAndSearch(t *testing.T) {
	if os.Getenv("XSV_LIVE_TEST") == "" {
		t.Skip("set XSV_LIVE_TEST=1 to scan the real session directories")
	}
	rep, err := Scan(Sources())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	t.Logf("sessions=%d missing=%v totalSize=%d", len(rep.Sessions), rep.Missing, rep.TotalSize)
	if len(rep.Sessions) == 0 {
		t.Fatal("expected at least one session on this machine")
	}
	bySource := map[string]int{}
	sizeBySource := map[string]int64{}
	untitled := map[string]int{}
	for _, s := range rep.Sessions {
		bySource[s.Source]++
		sizeBySource[s.Source] += s.Size
		if s.Title == "" {
			untitled[s.Source]++
		}
	}
	for src, n := range bySource {
		t.Logf("  source %-12s sessions=%3d size=%9d untitled=%d", src, n, sizeBySource[src], untitled[src])
	}
	for i, s := range rep.Sessions {
		if i >= 5 {
			break
		}
		t.Logf("  [%s] %s | %s | %s | %d B", s.Source, s.Project, s.Title, s.Path, s.Size)
	}

	// 绕开 sqlite，只用 projects 下的 jsonl，验证标题行（ai-title /
	// custom-title）能把标题补上——这正是之前 321/325 为空的原因。
	if os.Getenv("XSV_LIVE_TEST") != "" {
		wb := Source{ID: "wb-files", Label: "WorkBuddy(files)", Root: "~/.workbuddy/projects", Pattern: "*.jsonl", Depth: 2}
		wbRep, err := Scan([]Source{wb})
		if err != nil {
			t.Fatalf("workbuddy files scan: %v", err)
		}
		titled := 0
		for _, s := range wbRep.Sessions {
			if s.Title != "" {
				titled++
			}
		}
		t.Logf("workbuddy files: sessions=%d titled=%d", len(wbRep.Sessions), titled)
		if len(wbRep.Sessions) > 0 && titled == 0 {
			t.Fatal("title lines were not picked up")
		}
	}

	start := time.Now()
	res := Search(rep.Sessions, "合同", defaultSearchLimit, 10*time.Second)
	t.Logf("search: hits=%d files=%d scanned=%d took=%dms truncated=%v",
		len(res.Hits), res.Files, res.Scanned, res.TookMS, res.Truncated)
	if len(res.Hits) == 0 {
		t.Fatal("expected the word 合同 to appear in some transcript")
	}
	if res.TookMS > 10000 {
		t.Fatalf("search took %dms, over the 10s budget", res.TookMS)
	}
	_ = start
}
