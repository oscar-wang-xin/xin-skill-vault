package vault

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// 归档会被解包成技能再分发给各个 Agent：https 不能被降级成明文。
func TestDownloadFileRejectsPlainHTTPRemote(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "archive.zip")
	if err := downloadFile("http://example.com/x.zip", dest); err == nil {
		t.Fatal("expected a plain http download to be refused")
	}
	if _, err := os.Lstat(dest); err == nil {
		t.Fatal("nothing should have been written")
	}
}

// 重定向到明文地址必须被拒（哪怕是本机地址发出的重定向）。
func TestDownloadFileRejectsRedirectToHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/x.zip", http.StatusFound)
	}))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "archive.zip")
	err := downloadFile(server.URL+"/x.zip", dest)
	if err == nil {
		t.Fatal("expected the redirect to plain http to be refused")
	}
	if !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// 本机地址（127.0.0.1）仍然放行，测试与本地镜像都靠它。
func TestDownloadFileWritesLocalFileWithOwnerOnlyMode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("zip-bytes"))
	}))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "archive.zip")
	if err := downloadFile(server.URL+"/x.zip", dest); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dest)
	if err != nil || string(raw) != "zip-bytes" {
		t.Fatalf("content = %q, err = %v", raw, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(dest)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("mode = %o, want 600", perm)
		}
	}
}

// 超过单文件上限必须中止，并且不留下半截文件。
func TestDownloadFileRejectsOversizedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 不声明 Content-Length（chunked），逼出「边写边超限」这条路径。
		w.(http.Flusher).Flush()
		chunk := make([]byte, 1<<20)
		for written := int64(0); written <= maxSkillsShArchiveBytes; written += int64(len(chunk)) {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "archive.zip")
	err := downloadFile(server.URL+"/x.zip", dest)
	if err == nil {
		t.Fatal("expected an oversized download to fail")
	}
	if !strings.Contains(err.Error(), "200 MB") {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, statErr := os.Lstat(dest); statErr == nil {
		t.Fatal("oversized partial file should be removed")
	}
}

// 声明的 Content-Length 已经超限时不必开始写盘。
func TestDownloadFileRejectsDeclaredOversize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", maxSkillsShArchiveBytes+1))
		_, _ = io.WriteString(w, "small")
	}))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "archive.zip")
	if err := downloadFile(server.URL+"/x.zip", dest); err == nil {
		t.Fatal("expected a declared oversize to be refused")
	}
	if _, err := os.Lstat(dest); err == nil {
		t.Fatal("nothing should have been written")
	}
}
