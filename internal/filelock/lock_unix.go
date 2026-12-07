//go:build !windows

package filelock

import (
	"os"

	"golang.org/x/sys/unix"
)

// LockPath 获取一个独占文件锁；已被其他进程占用时返回错误。
func LockPath(path string) (*Lock, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		return nil, err
	}
	return &Lock{file: file}, nil
}

func unlockFile(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_UN)
}
