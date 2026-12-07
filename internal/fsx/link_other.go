//go:build !windows

package fsx

import "os"

func linkDir(source, dest, kind string) error {
	return os.Symlink(source, dest)
}
