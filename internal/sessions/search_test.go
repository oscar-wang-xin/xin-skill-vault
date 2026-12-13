package sessions

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSearchFindsChineseAndBuildsExcerpt(t *testing.T) {
	root := t.TempDir()
	writeJSONL(t, filepath.Join(root, "p", "a.jsonl"),
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"关于合同三层模型，我理解是报价→订单→发货三个层级"}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"这个方案可以考虑"}]}}`,
	)
	list := []Session{{ID: "claude:a", SourceID: "claude", Source: "Claude Code", Project: `D:\x`, Path: filepath.Join(root, "p", "a.jsonl")}}

	res := Search(list, "三层模型", 200, 5*time.Second)
	if len(res.Hits) != 1 {
		t.Fatalf("got %d hits, want 1", len(res.Hits))
	}
	h := res.Hits[0]
	if !strings.Contains(h.Excerpt, "三层模型") {
		t.Fatalf("excerpt must contain the query: %q", h.Excerpt)
	}
	if strings.Contains(h.Excerpt, `\"`) {
		t.Fatalf("excerpt must unescape quotes: %q", h.Excerpt)
	}
	if h.Line != 1 {
		t.Fatalf("Line = %d, want 1", h.Line)
	}
}

func TestSearchCapsHitsPerFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "p", "a.jsonl")
	lines := make([]string, 0, 50)
	for i := 0; i < 50; i++ {
		lines = append(lines, `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"合同 第`+itoa(i)+`条"}]}}`)
	}
	writeJSONL(t, path, lines...)
	list := []Session{{ID: "x", Path: path}}

	res := Search(list, "合同", 200, 5*time.Second)
	if len(res.Hits) != hitsPerFile {
		t.Fatalf("got %d hits, want the per-file cap %d", len(res.Hits), hitsPerFile)
	}
}

func TestSearchRespectsTotalLimit(t *testing.T) {
	root := t.TempDir()
	var list []Session
	for i := 0; i < 5; i++ {
		path := filepath.Join(root, "p", "a"+itoa(i)+".jsonl")
		writeJSONL(t, path, `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"合同"}]}}`)
		list = append(list, Session{ID: itoa(i), Path: path})
	}
	res := Search(list, "合同", 2, 5*time.Second)
	if len(res.Hits) != 2 {
		t.Fatalf("got %d hits, want 2", len(res.Hits))
	}
	if !res.Truncated {
		t.Fatal("expected Truncated when the limit stops the scan")
	}
}

func TestSearchEmptyQueryReturnsNothing(t *testing.T) {
	res := Search([]Session{{Path: "x"}}, "   ", 10, time.Second)
	if len(res.Hits) != 0 {
		t.Fatalf("expected no hits, got %d", len(res.Hits))
	}
}

// itoa avoids pulling strconv in for three call sites.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
