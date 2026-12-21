// Package trash moves files and directories to the operating system's
// trash.
//
// It deliberately does not implement a recycle bin of its own: copying a
// multi-hundred-megabyte directory into an app-private folder would double
// the disk usage of a cleanup that is supposed to free space. The system
// trash already offers "can be restored" without that cost.
package trash

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrTrashFull reports that the payload cannot fit in the system trash.
// Callers must surface this to the user instead of falling back to a
// permanent delete: on Windows the fallback happens silently.
var ErrTrashFull = errors.New("trash: not enough room in the system trash")

// ErrUnsupported reports a platform where no reliable trash API exists.
var ErrUnsupported = errors.New("trash: moving to the system trash is unavailable here")

// Result summarises a batch.
type Result struct {
	Moved  []string
	Failed []Failure
	// Skipped 是扫描之后已经不存在、因此被跳过的路径（不是失败，但要说出来）。
	Skipped []string
}

// Failure records one path that could not be moved.
type Failure struct {
	Path string
	Err  error
}

// OK reports whether every path was moved.
func (r Result) OK() bool { return len(r.Failed) == 0 }

// MovedBytes is filled by callers that know the payload size; the package
// itself only counts entries.
func (r Result) Count() int { return len(r.Moved) }

// Move sends each path to the system trash.
//
// Capacity is checked once for the whole batch before anything is touched,
// so a half-moved batch cannot happen because of a full trash. A path that
// disappears between the check and the move is reported as a failure; the
// caller decides whether that matters.
func Move(paths []string) (Result, error) {
	paths = cleanPaths(paths)
	if len(paths) == 0 {
		return Result{}, nil
	}
	for _, p := range paths {
		if err := validatePath(p); err != nil {
			return Result{}, err
		}
	}
	if err := ensureCapacity(paths); err != nil {
		return Result{}, err
	}

	res := Result{Moved: make([]string, 0, len(paths))}
	for _, p := range paths {
		if err := move(p); err != nil {
			res.Failed = append(res.Failed, Failure{Path: p, Err: err})
			continue
		}
		res.Moved = append(res.Moved, p)
	}
	return res, nil
}

// cleanPaths drops empties and duplicates while keeping the caller's order.
func cleanPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = filepath.Clean(p)
		if p == "" || p == "." || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// validatePath refuses locations where a trash operation would be a
// disaster rather than a cleanup.
func validatePath(p string) error {
	if !filepath.IsAbs(p) {
		return fmt.Errorf("trash: %q is not an absolute path", p)
	}
	if _, err := os.Lstat(p); err != nil {
		return fmt.Errorf("trash: %q: %w", p, err)
	}
	// The filesystem root or a drive root has no parent to move within.
	if parent := filepath.Dir(p); parent == p {
		return fmt.Errorf("trash: refusing to remove the filesystem root %q", p)
	}
	return nil
}

// PathSize returns the total size of a file or directory tree. Symlinks are
// counted as their own entry, never followed, so a link cannot drag an
// unrelated tree into the estimate.
func PathSize(p string) int64 {
	info, err := os.Lstat(p)
	if err != nil {
		return 0
	}
	if !info.IsDir() {
		return info.Size()
	}
	var total int64
	_ = filepath.WalkDir(p, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			total += fi.Size()
		}
		return nil
	})
	return total
}

// TotalSize sums PathSize over a batch.
func TotalSize(paths []string) int64 {
	var total int64
	for _, p := range paths {
		total += PathSize(p)
	}
	return total
}
