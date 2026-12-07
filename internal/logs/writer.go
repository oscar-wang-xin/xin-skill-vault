package logs

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// TeeWriter writes to the primary destination first. A secondary destination
// (typically stdout in GUI builds) is best-effort and cannot suppress file logs.
type TeeWriter struct {
	Primary   io.Writer
	Secondary io.Writer
}

func (t TeeWriter) Write(p []byte) (int, error) {
	n, err := t.Primary.Write(p)
	if n != len(p) && err == nil {
		err = io.ErrShortWrite
	}
	if t.Secondary != nil {
		_, _ = t.Secondary.Write(p)
	}
	return n, err
}

// DailyWriter appends to app-YYYY-MM-DD.log. Each Write opens and closes the
// file so the log can be cleared while the application is running.
type DailyWriter struct {
	Dir string
	Now func() time.Time
	mu  sync.Mutex
}

func (w *DailyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now
	if w.Now != nil {
		now = w.Now
	}
	if err := os.MkdirAll(w.Dir, 0o700); err != nil {
		return 0, err
	}
	name := filepath.Join(w.Dir, "app-"+now().Format("2006-01-02")+".log")
	file, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return file.Write(p)
}

// ErrorWriter appends to error.log. It also opens per write so clearing logs
// while running is safe on Windows.
type ErrorWriter struct {
	Dir string
	mu  sync.Mutex
}

const (
	maxErrorRecordSize = 256 << 10
	maxErrorLogSize    = 5 << 20
)

func (w *ErrorWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := os.MkdirAll(w.Dir, 0o700); err != nil {
		return 0, err
	}
	if len(p) > maxErrorRecordSize {
		p = append(p[:maxErrorRecordSize:maxErrorRecordSize], []byte("\n[truncated]\n")...)
	}
	path := filepath.Join(w.Dir, ErrorFileName)
	if info, err := os.Stat(path); err == nil && info.Size() >= maxErrorLogSize {
		rotated := filepath.Join(w.Dir, "error-"+time.Now().Format("20060102-150405.000000000")+".log")
		_ = os.Rename(path, rotated)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return file.Write(p)
}

// ErrorHandler mirrors ERROR records into error.log while leaving the normal
// application log untouched.
type ErrorHandler struct {
	base  slog.Handler
	error slog.Handler
}

func NewErrorHandler(base slog.Handler, dir string) slog.Handler {
	return &ErrorHandler{
		base: base,
		error: slog.NewTextHandler(&ErrorWriter{Dir: dir}, &slog.HandlerOptions{
			Level: slog.LevelError,
		}),
	}
}

func (h *ErrorHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.base.Enabled(ctx, level)
}

func (h *ErrorHandler) Handle(ctx context.Context, record slog.Record) error {
	if record.Level >= slog.LevelError {
		_ = h.error.Handle(ctx, record)
	}
	return h.base.Handle(ctx, record)
}

func (h *ErrorHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ErrorHandler{base: h.base.WithAttrs(attrs), error: h.error.WithAttrs(attrs)}
}

func (h *ErrorHandler) WithGroup(name string) slog.Handler {
	return &ErrorHandler{base: h.base.WithGroup(name), error: h.error.WithGroup(name)}
}
