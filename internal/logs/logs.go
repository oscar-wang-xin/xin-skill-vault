// Package logs owns the on-disk log files under ~/.xin-skill-vault/logs.
package logs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/appdir"
)

const (
	ErrorFileName        = "error.log"
	DefaultRetentionDays = 3
	MaxRetentionDays     = 30
)

// Dir returns the log directory for an application data layout.
func Dir(paths appdir.Paths) string {
	return filepath.Join(paths.AppDir, "logs")
}

// NormalizeRetention clamps the configured retention to the supported range.
func NormalizeRetention(days int) int {
	if days < 1 {
		return DefaultRetentionDays
	}
	if days > MaxRetentionDays {
		return MaxRetentionDays
	}
	return days
}

// IsLogFile reports whether name is one of the managed log files.
func IsLogFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".log")
}

// IsErrorLog reports whether name belongs to the error log family.
func IsErrorLog(name string) bool {
	name = strings.ToLower(name)
	return name == ErrorFileName || strings.HasPrefix(name, "error-")
}

// Prune removes log files modified before the retention cutoff.
func Prune(dir string, days int, now time.Time) (int, error) {
	if strings.TrimSpace(dir) == "" {
		return 0, fmt.Errorf("日志目录为空")
	}
	days = NormalizeRetention(days)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() || !IsLogFile(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err == nil {
			removed++
		}
	}
	return removed, nil
}

// Clear removes log files. Error logs are preserved unless includeErrors is true.
func Clear(dir string, includeErrors bool) (int, []string) {
	if strings.TrimSpace(dir) == "" {
		return 0, []string{"日志目录为空"}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, []string{err.Error()}
	}
	removed := 0
	var failed []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !IsLogFile(name) || (!includeErrors && IsErrorLog(name)) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		removed++
	}
	return removed, failed
}
