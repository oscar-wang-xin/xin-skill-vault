package ipc

// RestoreResult 是导入备份后的结果；真正应用在下次启动时完成。
type RestoreResult struct {
	Path            string `json:"path"`
	RestartRequired bool   `json:"restartRequired"`
}
