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
	payload := []byte("fake installer")
	sum := sha256.Sum256(payload)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	svc := &Service{paths: appdir.Paths{AppDir: t.TempDir()}}
	got, err := svc.DownloadUpdate(ipc.DownloadUpdateRequest{
		URL:    server.URL + "/xinskillvault-9.9.9-setup.exe",
		Name:   "xinskillvault-9.9.9-setup.exe",
		SHA256: fmt.Sprintf("%x", sum),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Size != int64(len(payload)) || got.Name != "xinskillvault-9.9.9-setup.exe" {
		t.Fatalf("download = %+v", got)
	}
	raw, err := os.ReadFile(got.Path)
	if err != nil || string(raw) != "fake installer" {
		t.Fatalf("content = %q, err = %v", raw, err)
	}
	// 校验记录要跟着安装包一起落盘，RunUpdate 才有得比。
	record, err := readUpdateSidecar(got.Path)
	if err != nil {
		t.Fatalf("sidecar: %v", err)
	}
	if record.Name != got.Name || record.SHA256 != fmt.Sprintf("%x", sum) {
		t.Fatalf("sidecar = %+v", record)
	}
}

// 没有任何校验值的下载必须被拒：整条更新链不能因为发布缺了 SHA256SUMS 就零校验。
func TestDownloadUpdateRejectsMissingChecksum(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("fake installer"))
	}))
	defer server.Close()

	svc := &Service{paths: appdir.Paths{AppDir: t.TempDir()}}
	_, err := svc.DownloadUpdate(ipc.DownloadUpdateRequest{
		URL:  server.URL + "/xinskillvault-9.9.9-setup.exe",
		Name: "xinskillvault-9.9.9-setup.exe",
	})
	if err == nil {
		t.Fatal("expected a download without any checksum to be refused")
	}
	if entries, _ := os.ReadDir(filepath.Join(svc.paths.AppDir, "updates")); len(entries) != 0 {
		t.Fatalf("updates dir should stay empty, got %v", entries)
	}
}

// 下载后被替换掉的安装包不能被运行。
func TestRunUpdateRejectsTamperedPackage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "updates")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(dir, "xinskillvault-9.9.9-setup.exe")
	if err := os.WriteFile(pkg, []byte("original payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum, err := hashFileSHA256(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeUpdateSidecar(pkg, updateSidecar{Name: filepath.Base(pkg), SHA256: sum}); err != nil {
		t.Fatal(err)
	}
	// 换掉文件内容（相当于「下载完到执行前」被替换）。
	if err := os.WriteFile(pkg, []byte("swapped payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := &Service{paths: appdir.Paths{AppDir: filepath.Dir(dir)}}
	if err := svc.RunUpdate(pkg); err == nil {
		t.Fatal("expected a tampered package to be refused")
	}
}

// 没有校验记录的安装包也不能运行。
func TestRunUpdateRejectsMissingSidecar(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "updates")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(dir, "xinskillvault-9.9.9-setup.exe")
	if err := os.WriteFile(pkg, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := &Service{paths: appdir.Paths{AppDir: filepath.Dir(dir)}}
	if err := svc.RunUpdate(pkg); err == nil {
		t.Fatal("expected a package without a sidecar to be refused")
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
		payloadSum := sha256.Sum256([]byte("local updater payload"))
		_, _ = w.Write([]byte(`{"version":"9.9.9","url":"https://example.com/releases/tag/v9.9.9","downloadUrl":"` +
			server.URL + `/xinskillvault-9.9.9-setup.exe","assetName":"xinskillvault-9.9.9-setup.exe","sha256":"` +
			fmt.Sprintf("%x", payloadSum) + `","notes":"## 模拟更新\n\n- 验证下载进度"}`))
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
	got, err := svc.DownloadUpdate(ipc.DownloadUpdateRequest{
		URL: info.DownloadURL, Name: info.AssetName, SHA256: info.SHA256,
	})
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
	// 等的是当前进程退出（带重试上限），不再靠固定睡 2 秒。
	for _, needle := range []string{"tasklist", "goto apply", "/S", `del "%~f0"`} {
		if !strings.Contains(text, needle) {
			t.Fatalf("script missing %q: %s", needle, text)
		}
	}
	if strings.Contains(text, "timeout /t 2 /nobreak") && !strings.Contains(text, "timeout /t 1 /nobreak") {
		t.Fatalf("script still sleeps a fixed 2s: %s", text)
	}
	if !strings.Contains(text, fmt.Sprintf(`set "oldpid=%d"`, os.Getpid())) {
		t.Fatalf("script does not wait for the current process: %s", text)
	}
}

// 脚本里对路径的插值必须防住批处理展开。
func TestBuildUpdateScriptEscapesPercent(t *testing.T) {
	install, err := updateInstallCommand(`C:\100%\xinskillvault-setup.exe`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(install, `100%%`) {
		t.Fatalf("install command does not escape %%: %s", install)
	}
	if _, err := updateInstallCommand(`C:\bad"name.exe`); err == nil {
		t.Fatal("expected a quote in the path to be refused")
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
