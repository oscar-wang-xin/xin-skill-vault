package filelock

import (
	"os"
)

// Lock 是进程级的文件锁；关闭文件时由操作系统释放。
type Lock struct {
	file *os.File
}

// Close 释放锁并关闭文件。
func (l *Lock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	_ = unlockFile(l.file)
	err := l.file.Close()
	l.file = nil
	return err
}
