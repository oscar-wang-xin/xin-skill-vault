// Package sessions lists and searches the conversation histories that AI
// tools keep on disk.
//
// The source list below is the single table to edit when a new tool
// appears, with the same shape as internal/agents/Entries for skill
// directories. Each row states how that tool stores its chats and, when
// they cannot be read, why — so a missing source is visible instead of
// silent.
//
// Three readable shapes exist:
//
//   - files: one JSONL transcript per session (Claude, Codex, pi). The list
//     needs the file's metadata plus its first few kilobytes.
//   - sqlite: the tool keeps its own session index (WorkBuddy, OpenCode,
//     Cherry Studio). Titles and cwd come straight from the table.
//   - kv: a key/value blob table (Cursor's state.vscdb). Rows are JSON.
//
// Search reads files as plain text. Transcripts are UTF-8 with Chinese
// stored verbatim, so a byte-level match is both enough and format-proof.
// Sessions that live only in a database are listed but not searched.
package sessions

import (
	"os"
	"path/filepath"
)

// Source 的可读形态。
const (
	// KindFiles scans a directory of JSONL transcripts.
	KindFiles = "files"
	// KindSQLite reads the tool's own session index.
	KindSQLite = "sqlite"
	// KindKV reads a key/value table whose rows hold JSON.
	KindKV = "kv"
	// KindCodexHistory reconstructs sessions from Codex's TUI projection cache.
	KindCodexHistory = "codex-history"
)

// 来源状态。空值按 ok 处理。
const (
	// StatusOK means the source is readable on this platform.
	StatusOK = "ok"
	// StatusUnsupported means the chats exist but cannot be read here.
	StatusUnsupported = "unsupported"
)

// 覆盖范围。
const (
	// CoverageFull means every chat the tool keeps locally is listed.
	CoverageFull = "full"
	// CoveragePartial means only one of several stores is readable, so the
	// list is shorter than what the tool itself shows.
	CoveragePartial = "partial"
)

// Source is one tool's session store.
type Source struct {
	ID    string
	Label string
	Kind  string
	// Root is the transcript directory (absolute or starting with ~).
	// SQLite and kv sources may leave it empty: those sessions have no
	// single file to open or search.
	Root string
	// Pattern / Depth are used by KindFiles.
	Pattern string
	Depth   int
	// Compressed 表示会话文件是 zstd 压缩的 jsonl（DeepSeek Harness）。
	Compressed bool
	// DBPath / Query are used by KindSQLite and KindKV.
	DBPath string
	Query  string
	// TimeLayout tells scanSQLite how to read the timestamp column:
	// "unix-ms" (default) or "iso".
	TimeLayout string
	// EnvVar / EnvSub：环境变量给出配置根时，会话目录是 $ENV/<EnvSub>。
	// 与工具自己的读取顺序一致，设了变量的用户才不会看到空列表。
	EnvVar string
	EnvSub string
	// SiblingPrefix / Marker 用于多账号扫描：家目录下以 SiblingPrefix
	// 开头、且含 Marker 子目录的目录，也是同一个工具的会话位置。
	SiblingPrefix string
	Marker        string
	// Status marks a row that is documented but not readable.
	Status string
	// Coverage tells whether the readable store holds every local chat.
	// partial means the tool also keeps chats somewhere this module cannot
	// read, so the list is shorter than the tool's own.
	Coverage string
	// Note explains the storage mechanism; Reason explains the blocker
	// when Status is unsupported.
	Note   string
	Reason string
}

// Sources is the session surface. One row per tool, readable or not.
func Sources() []Source {
	cfg, _ := os.UserConfigDir()
	return []Source{
		{
			ID:            "claude",
			Label:         "Claude Code",
			Kind:          KindFiles,
			Root:          "~/.claude/projects",
			Pattern:       "*.jsonl",
			Depth:         2,
			EnvVar:        "CLAUDE_CONFIG_DIR",
			EnvSub:        "projects",
			SiblingPrefix: ".claude",
			Marker:        "projects",
			Status:        StatusOK,
			Coverage:      CoverageFull,
			Note:          "每个会话一个 <uuid>.jsonl；cwd 与首条用户消息在文件头部；多账号按 CLAUDE_CONFIG_DIR 与 ~/.claude-* 展开",
		},
		{
			ID:            "codex",
			Label:         "Codex",
			Kind:          KindFiles,
			Root:          "~/.codex/sessions",
			Pattern:       "rollout-*.jsonl",
			Depth:         4,
			EnvVar:        "CODEX_HOME",
			EnvSub:        "sessions",
			SiblingPrefix: ".codex",
			Marker:        "sessions",
			Status:        StatusOK,
			Coverage:      CoverageFull,
			Note:          "sessions/YYYY/MM/DD/rollout-*.jsonl；首行 session_meta 带 cwd；多账号按 CODEX_HOME 与 ~/.codex-* 展开",
		},
		{
			ID:       "codex-tui",
			Label:    "Codex TUI cache",
			Kind:     KindCodexHistory,
			DBPath:   "~/.codex/thread_history_1.sqlite",
			Status:   StatusOK,
			Coverage: CoveragePartial,
			Note:     "thread_history_1.sqlite 的 thread_items 投影缓存；按 item_json 重建标题并滤掉 $/ 控制消息，仅列出不可单条删除",
		},
		{
			ID:       "pi",
			Label:    "pi",
			Kind:     KindFiles,
			Root:     "~/.pi/agent/sessions",
			Pattern:  "*.jsonl",
			Depth:    2,
			Status:   StatusOK,
			Coverage: CoverageFull,
			Note:     "sessions/<编码 cwd>/<时间戳>_<id>.jsonl；首行带 cwd",
		},
		{
			// 列别名与 OpenCode / Cherry 对齐，scanSQLite 只认
			// id/cwd/title/created/updated。
			ID:       "workbuddy",
			Label:    "WorkBuddy",
			Kind:     KindSQLite,
			Root:     "~/.workbuddy/projects",
			DBPath:   "~/.workbuddy/workbuddy.db",
			Status:   StatusOK,
			Coverage: CoverageFull,
			Note:     "会话索引在 workbuddy.db 的 sessions 表；projects/*.jsonl 是执行记录，取不到标题；app/sessions.json 是 8 月的旧索引，已弃用",
			Query: `SELECT id AS id, cwd AS cwd,
       COALESCE(NULLIF(custom_title, ''), title, '') AS title,
       created_at AS created, updated_at AS updated
FROM sessions
WHERE deleted_at IS NULL
ORDER BY updated_at DESC
LIMIT 500`,
		},
		{
			ID:       "opencode",
			Label:    "OpenCode",
			Kind:     KindSQLite,
			DBPath:   "~/.local/share/opencode/opencode.db",
			Status:   StatusOK,
			Coverage: CoverageFull,
			Note:     "会话全在 opencode.db 的 session_v2 表，没有单独文件；库内另有全文索引",
			Query: `SELECT id AS id, directory AS cwd,
       COALESCE(NULLIF(title, ''), slug, '') AS title,
       time_created AS created, time_updated AS updated
FROM session_v2
ORDER BY time_updated DESC
LIMIT 500`,
		},
		{
			// DeepSeek Harness 把会话压成 zstd：sessions/<编码 cwd>/
			// session-<id>/session.v4.jsonl.zstd。只解压头部就够拿 cwd 与标题。
			ID:         "dsh",
			Label:      "DeepSeek Harness",
			Kind:       KindFiles,
			Root:       "~/.dsh/sessions",
			Pattern:    "session.v*.jsonl.zstd",
			Depth:      3,
			Compressed: true,
			Status:     StatusOK,
			Coverage:   CoverageFull,
			Note:       "sessions/<编码 cwd>/session-<id>/session.v4.jsonl.zstd；zstd 压缩，按需解压头部",
		},
		{
			// Alma 桌面版把会话存在自己的 chat_threads.db 里（Electron 的
			// userData，Windows 是 %APPDATA%/alma）。无痕会话不计。
			ID:         "alma",
			Label:      "Alma",
			Kind:       KindSQLite,
			DBPath:     filepath.Join(cfg, "alma", "chat_threads.db"),
			TimeLayout: "iso",
			Status:     StatusOK,
			Coverage:   CoverageFull,
			Note:       "chat_threads.db 的 chat_threads 表（ISO 时间）；无痕会话不计；没有单个文件，只列标题",
			Query: `SELECT id AS id, '' AS cwd,
       COALESCE(title, '') AS title,
       created_at AS created, updated_at AS updated
FROM chat_threads
WHERE COALESCE(is_incognito, 0) = 0
ORDER BY updated_at DESC
LIMIT 500`,
		},
		{
			ID:         "cherry",
			Label:      "Cherry Studio",
			Kind:       KindSQLite,
			DBPath:     filepath.Join(cfg, "CherryStudio", "Data", "agents.db"),
			TimeLayout: "iso",
			Status:     StatusOK,
			Coverage:   CoveragePartial,
			Note:       "agents.db 只存 Agent 会话（ISO 时间）；主界面的普通对话在 IndexedDB，本模块读不到，因此列表短于应用内看到的数量",
			Query: `SELECT id AS id, '' AS cwd,
       COALESCE(NULLIF(name, ''), description, '') AS title,
       created_at AS created, updated_at AS updated
FROM sessions
ORDER BY updated_at DESC
LIMIT 500`,
		},
		{
			ID:       "cursor",
			Label:    "Cursor",
			Kind:     KindKV,
			DBPath:   filepath.Join(cfg, "Cursor", "User", "globalStorage", "state.vscdb"),
			Status:   StatusOK,
			Coverage: CoverageFull,
			Note:     "state.vscdb 的 cursorDiskKV，键是 composerData:<uuid>，值是 JSON；本机未安装，按公开格式实现",
			Query:    `SELECT key, value FROM cursorDiskKV WHERE key LIKE 'composerData:%'`,
		},

		{
			ID:     "doubao",
			Label:  "豆包",
			Kind:   "",
			Status: StatusUnsupported,
			Note:   "Chromium 壳，会话在 %LOCALAPPDATA%/Doubao/User Data/Default/IndexedDB",
			Reason: "会话存在 Chromium IndexedDB，没有可读的文本或 SQLite；清理页可看到它占用的真实路径",
		},
	}
}

// Unsupported returns the documented-but-unreadable rows.
func Unsupported(sources []Source) []Source {
	out := make([]Source, 0, 2)
	for _, s := range sources {
		if s.Status == StatusUnsupported {
			out = append(out, s)
		}
	}
	return out
}

// Partial returns readable rows whose local coverage is incomplete.
func Partial(sources []Source) []Source {
	out := make([]Source, 0, 2)
	for _, s := range sources {
		if s.Status != StatusUnsupported && s.Coverage == CoveragePartial {
			out = append(out, s)
		}
	}
	return out
}

// Readable returns the rows Scan should try.
func Readable(sources []Source) []Source {
	out := make([]Source, 0, len(sources))
	for _, s := range sources {
		if s.Status == StatusUnsupported {
			continue
		}
		out = append(out, s)
	}
	return out
}
