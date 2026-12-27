// Package errmsg 提供 Go 侧错误文案的中英双语转换。
//
// 调用点继续写中文（保持中文界面与既有测试不变），只在错误离开后端的出口统一翻译：
//   - internal/ipc.NewError / Wrap：Wails 绑定抛给前端的 AppError
//   - internal/mcpserver/protocol.go：MCP 工具级错误 result.isError
//   - 前端 captureServiceError：使用由本包词典生成的同源 TS 词典兜底 fmt.Errorf 直传
//
// 语言判定与前端 setLocale、i18n.go（托盘）、cmd/xin-helper/i18n.go 完全一致：
// 只有精确等于 "en" 才算英文，其余一律中文。
package errmsg

import (
	"sort"
	"strings"
	"sync/atomic"
	"unicode"
)

var english atomic.Bool

// SetLanguage 设置当前界面语言；"en" 为英文，其余中文。
func SetLanguage(lang string) {
	english.Store(lang == "en")
}

// English 返回当前是否为英文界面。
func English() bool {
	return english.Load()
}

type entry struct {
	zh string
	en string
}

var entries []entry

func init() {
	entries = make([]entry, 0, len(dict))
	for zh, en := range dict {
		entries = append(entries, entry{zh: zh, en: en})
	}
	// 长片段优先，避免短词先替换破坏长模板（比如「读取技能失败」与「读取技能索引失败」）。
	sort.Slice(entries, func(i, j int) bool {
		return len(entries[i].zh) > len(entries[j].zh)
	})
}

// Translate 在英文模式下把 msg 中的中文错误片段替换为英文；中文模式原样返回。
// 支持嵌套错误（如 "E_IO: 读取项目失败: open ...: no such file"）：逐片段替换，
// 保留 ASCII 错误码、格式化占位符（%s/%q/%d/%w）与原始路径。
func Translate(msg string) string {
	if msg == "" || !english.Load() || !strings.ContainsFunc(msg, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return msg
	}
	out := msg
	for _, e := range entries {
		if strings.Contains(out, e.zh) {
			out = strings.ReplaceAll(out, e.zh, e.en)
		}
	}
	return out
}
