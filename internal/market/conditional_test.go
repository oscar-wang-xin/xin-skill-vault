package market

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// 内容未变时第二次请求应命中 304，且不返回正文。
func TestFetchRecommendConditional(t *testing.T) {
	body := `{"schema_version":"1.0","updated_at":"2026-12-05","skills":[{"name":"a","title":"甲"}]}`
	var hits, notModified int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("ETag", `"v1"`)
		if r.Header.Get("If-None-Match") == `"v1"` {
			atomic.AddInt32(&notModified, 1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	first, err := FetchRecommend(context.Background(), server.URL, "", "")
	if err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	if first.NotModified {
		t.Fatal("first fetch should download the body")
	}
	if first.ETag != `"v1"` {
		t.Fatalf("etag = %q", first.ETag)
	}
	if len(first.Feed.Skills) != 1 {
		t.Fatalf("skills = %d", len(first.Feed.Skills))
	}

	second, err := FetchRecommend(context.Background(), server.URL, first.ETag, "")
	if err != nil {
		t.Fatalf("second fetch: %v", err)
	}
	if !second.NotModified {
		t.Fatal("second fetch should be reported as not modified")
	}
	if len(second.Feed.Skills) != 0 {
		t.Fatalf("304 should not carry a feed, got %d skills", len(second.Feed.Skills))
	}
	if notModified != 1 {
		t.Fatalf("server saw %d conditional hits, want 1", notModified)
	}
	if hits != 2 {
		t.Fatalf("server hits = %d, want 2", hits)
	}
}

// 内容变化后应重新拿到正文与新校验串。
func TestFetchRecommendPicksUpChanges(t *testing.T) {
	var version int32 = 1
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := atomic.LoadInt32(&version)
		etag := `"v1"`
		if current == 2 {
			etag = `"v2"`
		}
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write([]byte(`{"schema_version":"1.0","skills":[{"name":"a"}]}`))
	}))
	defer server.Close()

	first, err := FetchRecommend(context.Background(), server.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	atomic.StoreInt32(&version, 2)

	second, err := FetchRecommend(context.Background(), server.URL, first.ETag, "")
	if err != nil {
		t.Fatal(err)
	}
	if second.NotModified {
		t.Fatal("changed content must not be reported as not modified")
	}
	if second.ETag != `"v2"` {
		t.Fatalf("etag = %q, want the new one", second.ETag)
	}
}

// 只用 Last-Modified 的服务端也能命中。
func TestFetchRecommendLastModified(t *testing.T) {
	const stamp = "Fri, 05 Dec 2026 12:00:00 GMT"
	var conditional int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Last-Modified", stamp)
		if r.Header.Get("If-Modified-Since") == stamp {
			atomic.AddInt32(&conditional, 1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write([]byte(`{"schema_version":"1.0","skills":[{"name":"a"}]}`))
	}))
	defer server.Close()

	first, err := FetchRecommend(context.Background(), server.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if first.LastModified != stamp {
		t.Fatalf("lastModified = %q", first.LastModified)
	}
	second, err := FetchRecommend(context.Background(), server.URL, "", first.LastModified)
	if err != nil {
		t.Fatal(err)
	}
	if !second.NotModified {
		t.Fatal("expected 304 with If-Modified-Since")
	}
	if conditional != 1 {
		t.Fatalf("conditional hits = %d", conditional)
	}
}

// 服务端不给校验串时，每次都重新下载，行为保持正确。
func TestFetchRecommendWithoutValidators(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(`{"schema_version":"1.0","skills":[{"name":"a"}]}`))
	}))
	defer server.Close()

	for i := 0; i < 2; i++ {
		res, err := FetchRecommend(context.Background(), server.URL, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if res.NotModified {
			t.Fatal("no validators means the body is always returned")
		}
	}
	if hits != 2 {
		t.Fatalf("hits = %d, want 2", hits)
	}
}

// 技巧清单复用同一套条件请求。
func TestFetchPromptTipsConditional(t *testing.T) {
	var notModified int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"t1"`)
		if r.Header.Get("If-None-Match") == `"t1"` {
			atomic.AddInt32(&notModified, 1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write([]byte(`{"schema_version":"1.0","prompts":[{"id":"p1","title":"甲","content":"正文"}]}`))
	}))
	defer server.Close()

	first, err := FetchPromptTips(context.Background(), server.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Feed.Tips) != 1 || first.ETag != `"t1"` {
		t.Fatalf("unexpected first result: %+v", first)
	}
	second, err := FetchPromptTips(context.Background(), server.URL, first.ETag, "")
	if err != nil {
		t.Fatal(err)
	}
	if !second.NotModified {
		t.Fatal("expected 304 for unchanged tips feed")
	}
	if notModified != 1 {
		t.Fatalf("conditional hits = %d", notModified)
	}
}
