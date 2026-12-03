package logs

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPruneRemovesExpiredLogs(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "app-2026-01-01.log")
	fresh := filepath.Join(dir, "app-2026-01-10.log")
	for _, name := range []string{old, fresh} {
		if err := os.WriteFile(name, []byte("log"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	oldTime := now.Add(-4 * 24 * time.Hour)
	freshTime := now.Add(-1 * 24 * time.Hour)
	if err := os.Chtimes(old, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(fresh, freshTime, freshTime); err != nil {
		t.Fatal(err)
	}

	removed, err := Prune(dir, 3, now)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("expired log still exists: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("fresh log missing: %v", err)
	}
}

func TestClearKeepsErrorLogByDefault(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"app-2026-01-10.log", "error.log"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("log"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	removed, failed := Clear(dir, false)
	if len(failed) != 0 || removed != 1 {
		t.Fatalf("Clear = %d, %v", removed, failed)
	}
	if _, err := os.Stat(filepath.Join(dir, "error.log")); err != nil {
		t.Fatalf("error log should be preserved: %v", err)
	}
}

func TestClearWithErrorsRemovesAllLogs(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"app-2026-01-10.log", "error.log"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("log"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	removed, failed := Clear(dir, true)
	if len(failed) != 0 || removed != 2 {
		t.Fatalf("Clear = %d, %v", removed, failed)
	}
}

func TestErrorHandlerWritesOnlyErrorsToErrorLog(t *testing.T) {
	dir := t.TempDir()
	logger := slog.New(NewErrorHandler(slog.NewTextHandler(io.Discard, nil), dir))
	logger.Info("normal log")
	if _, err := os.Stat(filepath.Join(dir, ErrorFileName)); !os.IsNotExist(err) {
		t.Fatalf("error.log should not exist after info log: %v", err)
	}
	logger.Error("boom")
	raw, err := os.ReadFile(filepath.Join(dir, ErrorFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "boom") || strings.Contains(string(raw), "normal log") {
		t.Fatalf("unexpected error log: %s", raw)
	}
}

func TestTeeWriterKeepsPrimaryWhenSecondaryFails(t *testing.T) {
	var primary strings.Builder
	var secondary failWriter
	writer := TeeWriter{Primary: &primary, Secondary: secondary}
	if _, err := writer.Write([]byte("hello")); err != nil {
		t.Fatalf("TeeWriter returned secondary error: %v", err)
	}
	if primary.String() != "hello" {
		t.Fatalf("primary = %q", primary.String())
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
