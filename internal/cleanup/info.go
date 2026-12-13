package cleanup

import (
	"os"
	"path/filepath"
	"runtime"

	"xinskillvault/internal/fsx"
)

// Kind groups the read-only entries.
const (
	KindSessions = "sessions"
	KindDatabase = "database"
	KindStorage  = "storage"
)

// Info is one object that exists and can be large, but must not be removed
// from this module: deleting it loses history or corrupts an application.
type Info struct {
	Label  string `json:"label"`
	Path   string `json:"path"`
	Size   int64  `json:"size"` // 0 = not measured, shown as "—"
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

// InfoRule describes one read-only entry.
type InfoRule struct {
	Label string
	Path  string // 支持 ~
	Kind  string
	// Reason is shown to the user; it must say what breaks.
	Reason string
	// Measure enables a recursive size pass. It stays off for directory
	// trees that can hold gigabytes: walking them would make the whole
	// scan feel broken, and the size is not actionable here.
	Measure bool
}

// InfoRules is the "seen but not touchable" list.
func InfoRules() []InfoRule {
	cfg, _ := os.UserConfigDir()
	rules := []InfoRule{
		{
			Label:  "Claude Code 会话",
			Path:   "~/.claude/projects",
			Kind:   KindSessions,
			Reason: "对话历史；删了 --resume 里就没有了",
		},
		{
			Label:  "Codex 会话",
			Path:   "~/.codex/sessions",
			Kind:   KindSessions,
			Reason: "对话历史；归档由 Codex 自己管理",
		},
		{
			Label:  "pi 会话",
			Path:   "~/.pi/agent/sessions",
			Kind:   KindSessions,
			Reason: "对话历史",
		},
		{
			Label:   "OpenCode 数据库",
			Path:    "~/.local/share/opencode/opencode.db",
			Kind:    KindDatabase,
			Reason:  "删文件等于整库损坏，只能在 OpenCode 内清理",
			Measure: true,
		},
		{
			Label:  "WorkBuddy 数据",
			Path:   "~/.workbuddy",
			Kind:   KindStorage,
			Reason: "Electron 私有存储，文件级删除会破坏应用状态",
		},
		{
			Label:  "Cherry Studio 数据",
			Path:   filepath.Join(cfg, "CherryStudio"),
			Kind:   KindStorage,
			Reason: "Electron 私有存储，请用应用内的清理入口",
		},
		{
			Label:  "Cursor 数据",
			Path:   filepath.Join(cfg, "Cursor"),
			Kind:   KindStorage,
			Reason: "Electron 私有存储，请用应用内的清理入口",
		},
	}
	// 豆包的会话在 Chromium 的 IndexedDB 里，本地没有 sqlite 可读，只显示占用。
	if runtime.GOOS == "windows" {
		if cache, err := os.UserCacheDir(); err == nil {
			rules = append(rules, InfoRule{
				Label:  "豆包会话",
				Path:   filepath.Join(cache, "Doubao", "User Data", "Default", "IndexedDB"),
				Kind:   KindDatabase,
				Reason: "会话存在 IndexedDB 里，本模块只显示占用",
			})
		}
	}
	return rules
}

// ScanInfo reports the read-only entries that exist on this machine.
func ScanInfo() []Info {
	out := make([]Info, 0, len(InfoRules()))
	for _, r := range InfoRules() {
		p, err := fsx.ExpandHome(r.Path)
		if err != nil {
			continue
		}
		fi, err := os.Stat(p)
		if err != nil {
			continue // 没装就没有这一项
		}
		item := Info{Label: r.Label, Path: p, Kind: r.Kind, Reason: r.Reason}
		if r.Measure {
			if fi.IsDir() {
				size, _, _ := pathStats(p)
				item.Size = size
			} else {
				item.Size = fi.Size()
			}
		}
		out = append(out, item)
	}
	return out
}
