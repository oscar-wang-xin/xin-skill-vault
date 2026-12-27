package mcpserver

import (
	"encoding/json"
	"os"

	"xinskillvault/internal/errmsg"
)

// initLanguage 从 config.json 只读取 language 一个键，用于统一 MCP 错误文案的语言。
// 与 mcpAllowWrite 一样刻意不 import internal/config、不解析或返回其它字段
// （那里有私有 feed 地址与本机路径）；判定口径与前端、托盘、浮窗一致：精确 "en" 为英文。
func initLanguage(configFile string) {
	if configFile == "" {
		return
	}
	data, err := os.ReadFile(configFile)
	if err != nil {
		return
	}
	var cfg struct {
		Language string `json:"language"`
	}
	if json.Unmarshal(data, &cfg) == nil {
		errmsg.SetLanguage(cfg.Language)
	}
}
