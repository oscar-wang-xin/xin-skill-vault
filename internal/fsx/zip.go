package fsx

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ZipLimits 限制一次解压的资源占用，避免 zip bomb。
type ZipLimits struct {
	MaxEntries int
	MaxTotal   int64
	MaxFile    int64
	// Contains 非空时只解压路径里含有该片段（两侧补 /）的条目。
	// 用于从整个仓库的归档里取一个技能目录：计数与体积都只算被解压的部分。
	Contains string
}

// DefaultZipLimits：10k 条目、512 MB 总量、200 MB 单文件。
var DefaultZipLimits = ZipLimits{
	MaxEntries: 10000,
	MaxTotal:   512 << 20,
	MaxFile:    200 << 20,
}

// ZipResult 汇总一次解压。
type ZipResult struct {
	Files int
	Dirs  int
	Bytes int64
}

// ExtractZip 只读解压到空目录，拒绝路径穿越、绝对路径与符号链接条目。
func ExtractZip(archivePath, destDir string, limits ZipLimits) (ZipResult, error) {
	return extractZip(archivePath, destDir, limits, false)
}

// ExtractZipSkipSymlinks 与 ExtractZip 相同，但跳过符号链接条目；用于 GitHub 归档这类只读源。
func ExtractZipSkipSymlinks(archivePath, destDir string, limits ZipLimits) (ZipResult, error) {
	return extractZip(archivePath, destDir, limits, true)
}

func extractZip(archivePath, destDir string, limits ZipLimits, skipSymlinks bool) (ZipResult, error) {
	result := ZipResult{}
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return result, fmt.Errorf("open zip: %w", err)
	}
	defer reader.Close()

	if limits.MaxEntries <= 0 {
		limits = DefaultZipLimits
	}
	// 先按 Contains 选条目，再套上限：整个仓库可能上万条，
	// 但真正要装的只有一个技能目录。
	selected := reader.File
	if limits.Contains != "" {
		selected = make([]*zip.File, 0, len(reader.File))
		for _, f := range reader.File {
			if strings.Contains("/"+f.Name+"/", limits.Contains) {
				selected = append(selected, f)
			}
		}
	}
	if len(selected) > limits.MaxEntries {
		return result, fmt.Errorf("zip has too many entries: %d", len(selected))
	}

	root, err := filepath.Abs(destDir)
	if err != nil {
		return result, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return result, err
	}

	for _, entry := range selected {
		name := entry.Name
		if name == "" || strings.ContainsRune(name, 0) {
			return result, fmt.Errorf("invalid zip entry name")
		}
		if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") || filepath.IsAbs(name) {
			return result, fmt.Errorf("absolute path in zip: %s", name)
		}
		if strings.Contains(name, ":") {
			return result, fmt.Errorf("drive path in zip: %s", name)
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			if skipSymlinks {
				continue
			}
			return result, fmt.Errorf("symlink entry in zip: %s", name)
		}

		clean := filepath.Clean(filepath.FromSlash(name))
		if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			return result, fmt.Errorf("unsafe zip path: %s", name)
		}
		target := filepath.Join(root, clean)
		if !withinRoot(root, target) {
			return result, fmt.Errorf("zip path escapes destination: %s", name)
		}

		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return result, err
			}
			result.Dirs++
			continue
		}

		if entry.UncompressedSize64 > uint64(limits.MaxFile) {
			return result, fmt.Errorf("zip entry too large: %s", name)
		}
		if result.Bytes+int64(entry.UncompressedSize64) > limits.MaxTotal {
			return result, fmt.Errorf("zip expands beyond %d bytes", limits.MaxTotal)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return result, err
		}
		if err := extractZipFile(entry, target, limits.MaxFile); err != nil {
			return result, err
		}
		result.Files++
		result.Bytes += int64(entry.UncompressedSize64)
	}
	return result, nil
}

func extractZipFile(entry *zip.File, target string, maxFile int64) error {
	in, err := entry.Open()
	if err != nil {
		return fmt.Errorf("open zip entry %s: %w", entry.Name, err)
	}
	defer in.Close()

	mode := entry.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	written, err := io.Copy(out, io.LimitReader(in, maxFile+1))
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write zip entry %s: %w", entry.Name, err)
	}
	if written > maxFile {
		return fmt.Errorf("zip entry exceeds limit: %s", entry.Name)
	}
	return nil
}

func withinRoot(root, path string) bool {
	root = filepath.Clean(root)
	path = filepath.Clean(path)
	if path == root {
		return true
	}
	return strings.HasPrefix(path, root+string(os.PathSeparator))
}
