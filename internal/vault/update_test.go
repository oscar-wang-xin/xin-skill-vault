package vault

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseAtomRelease(t *testing.T) {
	feed := `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.2.6</id>
    <updated>2026-12-03T00:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/example/repo/releases/tag/v0.2.6"/>
    <title>v0.2.6</title>
  </entry>
</feed>`

	tag, pageURL, published, err := parseAtomRelease([]byte(feed), "https://github.com/example/repo/releases.atom")
	if err != nil {
		t.Fatalf("parseAtomRelease() error = %v", err)
	}
	if tag != "v0.2.6" {
		t.Fatalf("tag = %q, want v0.2.6", tag)
	}
	if pageURL != "https://github.com/example/repo/releases/tag/v0.2.6" {
		t.Fatalf("pageURL = %q", pageURL)
	}
	if published != "2026-12-03T00:00:00Z" {
		t.Fatalf("published = %q", published)
	}
}

func TestCheckUpdateAtomAt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/atom+xml")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <updated>2026-12-03T00:00:00Z</updated>
    <link rel="alternate" type="text/html" href="%s/releases/tag/v9.9.9"/>
    <title>v9.9.9</title>
  </entry>
</feed>`, "http://"+r.Host)
	}))
	defer server.Close()

	info, err := (&Service{}).checkUpdateAtomAt(context.Background(), server.URL+"/releases.atom")
	if err != nil {
		t.Fatalf("checkUpdateAtomAt() error = %v", err)
	}
	if info.Latest != "v9.9.9" || !info.HasUpdate {
		t.Fatalf("latest = %q, hasUpdate = %v", info.Latest, info.HasUpdate)
	}
	// 包名随安装范围变化：用户级装入 %LOCALAPPDATA%\Programs，机器级装进 Program Files
	wantName := "xinskillvault-9.9.9-" + installScope() + "-setup.exe"
	wantURL := server.URL + "/releases/download/v9.9.9/" + wantName
	if info.DownloadURL != wantURL {
		t.Fatalf("downloadURL = %q, want %q", info.DownloadURL, wantURL)
	}
	if info.AssetName != wantName {
		t.Fatalf("assetName = %q, want %q", info.AssetName, wantName)
	}
	if want := server.URL + "/releases/download/v9.9.9/SHA256SUMS.txt"; info.ChecksumURL != want {
		t.Fatalf("checksumURL = %q, want %q", info.ChecksumURL, want)
	}
	if info.URL != server.URL+"/releases/tag/v9.9.9" {
		t.Fatalf("page URL = %q", info.URL)
	}
}
