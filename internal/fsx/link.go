package fsx

import "fmt"

// LinkDir 创建目录链接：Windows 可按配置选择 junction 或 symlink。
func LinkDir(source, dest, kind string) error {
	if err := linkDir(source, dest, kind); err != nil {
		return fmt.Errorf("link dir: %w", err)
	}
	return nil
}
