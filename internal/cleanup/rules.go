// Package cleanup finds the intermediate files AI tools leave behind and
// sends them to the system trash.
//
// It never touches session histories, databases, Electron private storage
// or anything inside a project directory. Every rule carries a written
// evidence line: a rule without a reason is a rule that will one day delete
// something the user needed.
package cleanup

// Risk describes what a user loses when the item is cleaned.
type Risk string

const (
	// RiskSafe means the content is a cache, a log, or a package that the
	// tool re-creates on demand.
	RiskSafe Risk = "safe"
	// RiskRecoverable means the content is still obtainable but not
	// automatically: an old installer, a rotated log archive.
	RiskRecoverable Risk = "recoverable"
)

// Category groups rules for the UI filter.
type Category string

const (
	CategoryVersion Category = "version"
	CategoryCache   Category = "cache"
	CategoryLog     Category = "log"
	CategoryTemp    Category = "temp"
)

// KeepPolicy decides which entries inside a versioned directory stay.
type KeepPolicy struct {
	Kind  string // "all", "newest", "age"
	Count int    // newest: entries to keep
	Days  int    // age: keep entries modified within this many days
}

// Rule is one cleanup source.
type Rule struct {
	ID       string
	Label    string
	Category Category
	// Root is an absolute path or starts with ~.
	Root string
	// DirPattern matches versioned child directories. Empty means the root
	// itself is the item.
	DirPattern string
	Keep       KeepPolicy
	Risk       Risk
	// Evidence explains why deleting this is acceptable. Required.
	Evidence string
	// Processes must not be running while the item is moved.
	Processes []string
}

// Rules is the whole cleanup surface. Adding a tool means adding a line
// here, not writing a new scanner.
func Rules() []Rule {
	return []Rule{
		{
			ID:         "codex-old-releases",
			Label:      "Codex 旧版本",
			Category:   CategoryVersion,
			Root:       "~/.codex/packages/standalone/releases",
			DirPattern: `^\d+\.\d+\.\d+-`,
			Keep:       KeepPolicy{Kind: "newest", Count: 1},
			Risk:       RiskSafe,
			Evidence:   "Codex Desktop 每升级一次就在 releases 下留一份完整安装包（实测 0.174/0.175/0.177 各约 550 MB），旧版本可重新下载。",
			Processes:  []string{"codex", "Codex"},
		},
		{
			ID:        "pi-npm-cache",
			Label:     "pi npm 缓存",
			Category:  CategoryCache,
			Root:      "~/.pi/agent/npm",
			Keep:      KeepPolicy{Kind: "all"},
			Risk:      RiskSafe,
			Evidence:  "pi 的内置 npm 缓存目录，npm 会按需重新下载，删除不影响已安装内容。",
			Processes: []string{"pi"},
		},
		{
			ID:        "pi-tmp",
			Label:     "pi 临时目录",
			Category:  CategoryTemp,
			Root:      "~/.pi/agent/tmp",
			Keep:      KeepPolicy{Kind: "all"},
			Risk:      RiskSafe,
			Evidence:  "pi 的临时工作目录，实测 158 MB；进程重启后会重建。",
			Processes: []string{"pi"},
		},
		{
			ID:        "opencode-logs",
			Label:     "OpenCode 日志",
			Category:  CategoryLog,
			Root:      "~/.local/share/opencode/log",
			Keep:      KeepPolicy{Kind: "all"},
			Risk:      RiskSafe,
			Evidence:  "OpenCode 的运行日志目录（实测 7.5 MB），不含会话数据；会话在 opencode.db 里，本模块不碰。",
			Processes: []string{"opencode"},
		},
		{
			ID:        "claude-cache",
			Label:     "Claude Code 缓存",
			Category:  CategoryCache,
			Root:      "~/.claude/cache",
			Keep:      KeepPolicy{Kind: "all"},
			Risk:      RiskSafe,
			Evidence:  "Claude Code 的可刷新缓存（changelog.md 等）；会话记录在 ~/.claude/projects，不在此列。",
			Processes: []string{"claude"},
		},
	}
}
