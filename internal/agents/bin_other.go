//go:build !windows

package agents

// registryPATH 在非 Windows 平台没有对应环境变量存储。
func registryPATH() []string { return nil }
