//go:build darwin

package trash

import (
	"fmt"
	"os/exec"
	"strings"
)

// move asks Finder to delete the path, which is the only documented way to
// land in the user's Trash with "Put Back" metadata intact. Moving the file
// into ~/.Trash by hand would lose that.
func move(path string) error {
	// "--" ends option parsing so a path starting with "-" stays an argv
	// entry instead of becoming a flag. argv keeps the path out of the
	// AppleScript source, which would otherwise need quoting.
	cmd := exec.Command("osascript",
		"-e", "on run argv",
		"-e", `tell application "Finder" to delete POSIX file (item 1 of argv)`,
		"-e", "end run",
		"--", path,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("trash: Finder refused: %s", msg)
	}
	return nil
}

// ensureCapacity is a no-op on macOS: the Trash shares the volume's free
// space and has no separate quota to exceed.
func ensureCapacity([]string) error { return nil }
