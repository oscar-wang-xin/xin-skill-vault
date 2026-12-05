package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// writeJSONCache 把值原子写进缓存文件。
//
// 先写到同目录的临时文件再 rename，避免读到写了一半的内容；
// 临时文件用 CreateTemp 生成，并发写时不会互相覆盖同一个名字。
func writeJSONCache(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
