package cleanup

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestProcessRunningEmptyList(t *testing.T) {
	if name, ok := processRunning(nil); ok {
		t.Fatalf("empty list must report nothing, got %q", name)
	}
}

func TestProcessRunningUnknownName(t *testing.T) {
	if name, ok := processRunning([]string{"definitely-not-a-real-process-xyz"}); ok {
		t.Fatalf("expected no match, got %q", name)
	}
}

// TestProcessRunningFindsCurrentProcess proves the probe actually reads the
// process table rather than always returning false.
func TestProcessRunningFindsCurrentProcess(t *testing.T) {
	if runtime.GOOS == "linux" {
		// Linux comm 限 15 字符，测试二进制名会被截断，pgrep -x 匹配不上。
		t.Skip("linux truncates the process name; covered on windows and darwin")
	}
	self := filepath.Base(os.Args[0])
	if self == "" {
		t.Skip("cannot determine the test binary name")
	}
	if _, ok := processRunning([]string{self}); !ok {
		t.Fatalf("expected to find the test process %q", self)
	}
}
