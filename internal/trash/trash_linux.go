//go:build linux

package trash

import (
	"fmt"
	"os/exec"
	"strings"
)

// move uses the freedesktop trash specification through gio. Anything else
// (a hand-rolled ~/.local/share/Trash layout) would miss the metadata file
// that desktop environments expect when restoring.
func move(path string) error {
	if _, err := exec.LookPath("gio"); err != nil {
		return fmt.Errorf("%w: install gvfs to get the gio command", ErrUnsupported)
	}
	out, err := exec.Command("gio", "trash", path).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("trash: gio trash failed: %s", msg)
	}
	return nil
}

// ensureCapacity is a no-op on Linux: the trash lives on the same volume and
// has no separate quota beyond free space.
func ensureCapacity([]string) error { return nil }
