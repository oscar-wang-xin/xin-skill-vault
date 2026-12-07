package market

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseIndex(t *testing.T) {
	items, err := Parse([]byte(`{"name":"Demo Market","skills":[{"slug":"demo","name":"Demo","version":"1.0.0","downloadUrl":"https://example.com/demo.zip","tags":["x"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Slug != "demo" || items[0].DownloadURL == "" {
		t.Fatalf("items = %+v", items)
	}
}

func TestParseTopLevelArray(t *testing.T) {
	items, err := Parse([]byte(`[{"slug":"a","name":"A"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "a" {
		t.Fatalf("items = %+v", items)
	}
}

func TestParseRejectsInvalidURL(t *testing.T) {
	if _, err := Parse([]byte(`{"skills":[{"slug":"x","name":"X","downloadUrl":"file:///tmp/x.zip"}]}`)); err == nil {
		t.Fatal("expected invalid downloadUrl error")
	}
}

func TestFetch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"Local","skills":[{"slug":"one","name":"One"}]}`))
	}))
	defer server.Close()

	items, source, err := Fetch(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || source != "Local" {
		t.Fatalf("items=%+v source=%q", items, source)
	}
}

func TestFetchWithMetaNotModified(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write([]byte(`{"skills":[{"slug":"one","name":"One"}]}`))
	}))
	defer server.Close()
	result, err := FetchWithMeta(context.Background(), server.URL, `"v1"`, "")
	if err != nil {
		t.Fatal(err)
	}
	if !result.NotModified || result.ETag != `"v1"` {
		t.Fatalf("304 result = %+v", result)
	}
}
