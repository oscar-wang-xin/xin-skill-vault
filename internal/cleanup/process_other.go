//go:build !windows

package cleanup

import (
	"os/exec"
	"strings"
)

// processRunning uses pgrep, which exists on both macOS and Linux. A
// missing pgrep just means "not running": the trash move is still safe,
// only less polite.
func processRunning(names []string) (string, bool) {
	for _, n := range names {
		if strings.TrimSpace(n) == "" {
			continue
		}
		exe := strings.TrimSuffix(n, ".exe")
		if err := exec.Command("pgrep", "-x", exe).Run(); err == nil {
			return n, true
		}
	}
	return "", false
}
