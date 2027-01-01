package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/ipc"
	"xinskillvault/internal/vault"
)

// 效果附件的只读路由：正常返回文件、支持 Range（视频拖进度）、未知 id 404、其它路径放行。
func TestPromptAssetMiddleware(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "pa_ok.png")
	body := []byte("0123456789")
	if err := os.WriteFile(file, body, 0o600); err != nil {
		t.Fatal(err)
	}

	old := promptAssetFileInfo
	promptAssetFileInfo = func(_ *vault.Service, id string, thumb bool) (ipc.PromptAssetFileDTO, error) {
		if id != "pa_ok" || thumb {
			return ipc.PromptAssetFileDTO{}, ipc.NewError(ipc.CodeNotFound, "效果附件不存在")
		}
		return ipc.PromptAssetFileDTO{Path: file, Mime: "image/png"}, nil
	}
	t.Cleanup(func() { promptAssetFileInfo = old })

	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusNoContent)
	})
	h := promptAssetMiddleware(nil)(next)

	// 正常返回文件本体与 MIME。
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/__prompt-assets/pa_ok", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != string(body) {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("content-type = %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("nosniff = %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != "" {
		t.Fatalf("image Content-Disposition = %q, want empty", got)
	}

	// 内联白名单之外的 MIME（例如 html）强制下载，避免被当网页在本应用源里执行脚本。
	htmlFile := filepath.Join(dir, "pa_html.html")
	if err := os.WriteFile(htmlFile, []byte("<script></script>"), 0o600); err != nil {
		t.Fatal(err)
	}
	promptAssetFileInfo = func(_ *vault.Service, id string, thumb bool) (ipc.PromptAssetFileDTO, error) {
		if thumb {
			return ipc.PromptAssetFileDTO{}, ipc.NewError(ipc.CodeNotFound, "效果附件不存在")
		}
		switch id {
		case "pa_ok":
			return ipc.PromptAssetFileDTO{Path: file, Mime: "image/png"}, nil
		case "pa_html":
			return ipc.PromptAssetFileDTO{Path: htmlFile, Mime: "text/html"}, nil
		}
		return ipc.PromptAssetFileDTO{}, ipc.NewError(ipc.CodeNotFound, "效果附件不存在")
	}
	recH := httptest.NewRecorder()
	h.ServeHTTP(recH, httptest.NewRequest(http.MethodGet, "/__prompt-assets/pa_html", nil))
	if recH.Code != http.StatusOK {
		t.Fatalf("html status = %d", recH.Code)
	}
	if got := recH.Header().Get("Content-Disposition"); got != "attachment" {
		t.Fatalf("html Content-Disposition = %q, want attachment", got)
	}

	// Range 请求 → 206 分段（视频拖动进度依赖它）。
	req := httptest.NewRequest(http.MethodGet, "/__prompt-assets/pa_ok", nil)
	req.Header.Set("Range", "bytes=0-3")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusPartialContent || rec2.Body.String() != "0123" {
		t.Fatalf("range status=%d body=%q", rec2.Code, rec2.Body.String())
	}

	// 不存在的 id、缩略图请求 → 404。
	for _, path := range []string{"/__prompt-assets/pa_missing", "/__prompt-assets/pa_ok?thumb=1"} {
		rec3 := httptest.NewRecorder()
		h.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, path, nil))
		if rec3.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want 404", path, rec3.Code)
		}
	}

	// 其它路径原样交给后面的处理器。
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, httptest.NewRequest(http.MethodGet, "/index.html", nil))
	if rec4.Code != http.StatusNoContent || !nextCalled {
		t.Fatalf("other path: status=%d nextCalled=%v", rec4.Code, nextCalled)
	}
}
