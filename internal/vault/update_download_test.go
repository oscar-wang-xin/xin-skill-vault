package vault

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestDownloadUpdateWritesPackage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("fake installer"))
	}))
	defer server.Close()

	svc := &Service{paths: appdir.Paths{AppDir: t.TempDir()}}
	got, err := svc.DownloadUpdate(ipc.DownloadUpdateRequest{
		URL:  server.URL + "/xinskillvault-9.9.9-setup.exe",
		Name: "xinskillvault-9.9.9-setup.exe",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Size != int64(len("fake installer")) || got.Name != "xinskillvault-9.9.9-setup.exe" {
		t.Fatalf("download = %+v", got)
	}
	raw, err := os.ReadFile(got.Path)
	if err != nil || string(raw) != "fake installer" {
		t.Fatalf("content = %q, err = %v", raw, err)
	}
}

func TestDownloadUpdateVerifiesChecksum(t *testing.T) {
	data := []byte("fake installer")
	sum := sha256.Sum256(data)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pkg.exe":
			_, _ = w.Write(data)
		case "/SHA256SUMS.txt":
			_, _ = fmt.Fprintf(w, "%x *xinskillvault-9.9.9-setup.exe\n", sum)
		case "/bad.txt":
			_, _ = w.Write([]byte(strings.Repeat("0", 64) + "  xinskillvault-9.9.9-setup.exe\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := &Service{paths: appdir.Paths{AppDir: t.TempDir()}}
	if _, err := svc.DownloadUpdate(ipc.DownloadUpdateRequest{
		URL:         server.URL + "/pkg.exe",
		Name:        "xinskillvault-9.9.9-setup.exe",
		ChecksumURL: server.URL + "/SHA256SUMS.txt",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DownloadUpdate(ipc.DownloadUpdateRequest{
		URL:         server.URL + "/pkg.exe",
		Name:        "xinskillvault-9.9.9-setup.exe",
		ChecksumURL: server.URL + "/bad.txt",
	}); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("want checksum mismatch, got %v", err)
	}
}

func TestDownloadUpdateRejectsNonHTTP(t *testing.T) {
	svc := &Service{paths: appdir.Paths{AppDir: t.TempDir()}}
	if _, err := svc.DownloadUpdate(ipc.DownloadUpdateRequest{URL: "file:///secret.exe"}); err == nil {
		t.Fatal("expected non-http URL to be rejected")
	}
}

func TestRunUpdateRejectsPathOutsideUpdates(t *testing.T) {
	root := t.TempDir()
	svc := &Service{paths: appdir.Paths{AppDir: root}}
	outside := filepath.Join(root, "outside.exe")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.RunUpdate(outside); err == nil {
		t.Fatal("expected path outside updates to be rejected")
	}
}

func TestLocalUpdateCheckAndDownload(t *testing.T) {
	isolateReleaseRepo(t)
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"9.9.9","url":"https://example.com/releases/tag/v9.9.9","downloadUrl":"` + server.URL + `/xinskillvault-9.9.9-setup.exe","assetName":"xinskillvault-9.9.9-setup.exe","notes":"## 模拟更新\n\n- 验证下载进度"}`))
	})
	mux.HandleFunc("/xinskillvault-9.9.9-setup.exe", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("local updater payload"))
	})
	svc.cfg.UpdateRepo = ""
	svc.cfg.UpdateManifests = []string{server.URL + "/manifest.json"}
	info, err := svc.CheckUpdate()
	if err != nil || !info.HasUpdate {
		t.Fatalf("check = %+v, err = %v", info, err)
	}
	if info.Notes != "## 模拟更新\n\n- 验证下载进度" {
		t.Fatalf("notes = %q", info.Notes)
	}
	if want := runtime.GOOS == "windows"; info.CanInstall != want {
		t.Fatalf("CanInstall = %v, want %v", info.CanInstall, want)
	}
	// 非 Windows 只允许提示版本并跳转发布页，不保留安装包地址。
	if runtime.GOOS != "windows" {
		if info.DownloadURL != "" || info.AssetName != "" {
			t.Fatalf("non-Windows update still exposes installer: %+v", info)
		}
		return
	}
	if info.DownloadURL == "" {
		t.Fatalf("Windows update has no download URL: %+v", info)
	}
	got, err := svc.DownloadUpdate(ipc.DownloadUpdateRequest{URL: info.DownloadURL, Name: info.AssetName})
	if err != nil || got.Size == 0 {
		t.Fatalf("download = %+v, err = %v", got, err)
	}
}

func TestWriteUpdateScriptWaitsAndRestarts(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "xinskillvault-9.9.9-setup.exe")
	if err := os.WriteFile(pkg, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	script, err := writeUpdateScript(pkg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, needle := range []string{"timeout /t 2", "/S", `del "%~f0"`} {
		if !strings.Contains(text, needle) {
			t.Fatalf("script missing %q: %s", needle, text)
		}
	}
}

func TestDownloadUpdateRejectsRemoteHTTP(t *testing.T) {
	svc := &Service{paths: appdir.Paths{AppDir: t.TempDir()}}
	if _, err := svc.DownloadUpdate(ipc.DownloadUpdateRequest{URL: "http://example.com/xinskillvault-9.9.9-setup.exe"}); err == nil {
		t.Fatal("expected remote http URL to be rejected")
	}
}

func TestUpdateProgressWriterReportsBytes(t *testing.T) {
	var gotDone, gotTotal int64
	writer := &updateProgressWriter{
		writer:   io.Discard,
		total:    100,
		lastSent: time.Now().Add(-time.Second),
		onUpdate: func(done, total int64) {
			gotDone, gotTotal = done, total
		},
	}
	if _, err := writer.Write([]byte("12345")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if gotDone != 5 || gotTotal != 100 {
		t.Fatalf("progress = %d/%d, want 5/100", gotDone, gotTotal)
	}
}
