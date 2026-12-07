package vault

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// captureLogs 把默认 logger 换成缓冲区，返回读取函数。
func captureLogs(t *testing.T) func() string {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf.String
}

// 每次操作都要留下耗时字段，否则日志里看不出慢在哪一步。
func TestTrackOpRecordsDuration(t *testing.T) {
	logs := captureLogs(t)

	done := trackOp("scan")
	done("total", 3)

	out := logs()
	if !strings.Contains(out, `msg="scan finished"`) {
		t.Fatalf("message missing: %q", out)
	}
	if !strings.Contains(out, "took=") {
		t.Fatalf("duration missing: %q", out)
	}
	if !strings.Contains(out, "total=3") {
		t.Fatalf("extra fields missing: %q", out)
	}
	if !strings.Contains(out, "level=INFO") {
		t.Fatalf("fast operation should log at INFO: %q", out)
	}
}

// 超过阈值要升到 WARN，方便直接筛「慢操作」。
func TestTrackOpWarnsWhenSlow(t *testing.T) {
	logs := captureLogs(t)
	old := slowOpThreshold
	slowOpThreshold = time.Nanosecond
	t.Cleanup(func() { slowOpThreshold = old })

	done := trackOp("backup")
	time.Sleep(time.Millisecond)
	done()

	out := logs()
	if !strings.Contains(out, "level=WARN") {
		t.Fatalf("slow operation should log at WARN: %q", out)
	}
	if !strings.Contains(out, `msg="backup finished"`) {
		t.Fatalf("message missing: %q", out)
	}
}
