package fsx

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// CopyDir 递归复制目录，保留文件权限；不跟随符号链接。
func CopyDir(src, dst string) error {
	// 源目录本身可能是 junction/symlink。WalkDir 不会跟进去，Windows 上还会报
	// "Incorrect function"，所以先解析到真实目录再遍历。
	if target, err := os.Readlink(src); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(src), target)
		}
		src = target
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("destination exists: %s", dst)
	} else if !os.IsNotExist(err) {
		return err
	}
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return CopyFile(path, target, info.Mode().Perm())
	})
}

// IsLinkTo 判断 path 是否为指向 source 的符号链接或 Windows junction。
func IsLinkTo(path, source string) bool {
	if _, err := os.Lstat(path); err != nil {
		return false
	}
	// Windows junction 不一定带 ModeSymlink，但 Readlink 仍能读出目标。
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	srcAbs, err := filepath.Abs(source)
	if err != nil {
		return false
	}
	dstAbs, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	// Windows 路径大小写不敏感：D:\Foo 与 d:\foo 是同一个目录，
	// 按字符串比较会把正确链接判成指向别处；8.3 短名与长名（RUNNER~1 / runneradmin）
	// 也指同一个目录，统一走 CanonicalPath 展开后再比。
	srcAbs = CanonicalPath(srcAbs)
	dstAbs = CanonicalPath(dstAbs)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(srcAbs, dstAbs)
	}
	return srcAbs == dstAbs
}
