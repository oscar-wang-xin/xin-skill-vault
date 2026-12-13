package fsx

import (
	"os"
	"path/filepath"
	"strings"
)

// ExpandHome turns a leading "~" into the user's home directory. Paths that
// do not start with "~" are returned unchanged, so callers can pass rule
// roots through without branching.
func ExpandHome(p string) (string, error) {
	if !strings.HasPrefix(p, "~") {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/")
	rest = strings.TrimPrefix(rest, `\`)
	if rest == "" {
		return home, nil
	}
	return filepath.Join(home, rest), nil
}
