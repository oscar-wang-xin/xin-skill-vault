package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// maxSessionsPerSource caps how many files a single source contributes. A
// user with years of history should still see a responsive list.
const maxSessionsPerSource = 500

// headBytes is how much of a transcript is read to find cwd and the first
// user line. Codex puts a large base_instructions blob in its first line
// and an AGENTS.md turn right after, so 64 KB is not always enough.
const headBytes = 256 * 1024

// Session is one transcript file.
type Session struct {
	ID       string    `json:"id"`
	SourceID string    `json:"sourceId"`
	Source   string    `json:"source"`
	Project  string    `json:"project"`
	Title    string    `json:"title"`
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Updated  time.Time `json:"updated"`
}

// Report is one listing pass.
type Report struct {
	Sessions []Session `json:"sessions"`
	Missing  []string  `json:"missing"`
	// Unsupported lists tools whose chats exist but cannot be read here.
	Unsupported []Source `json:"unsupported"`
	// Partial lists readable tools whose list is shorter than what the
	// application itself shows.
	Partial   []Source `json:"partial"`
	TotalSize int64    `json:"totalSize"`
}

// Scan lists every session file under the given sources.
func Scan(sources []Source) (Report, error) {
	rep := Report{
		Sessions:    []Session{},
		Missing:     []string{},
		Unsupported: Unsupported(sources),
		Partial:     Partial(sources),
	}
	for _, src := range Readable(sources) {
		if src.Kind == KindSQLite || src.Kind == KindKV || src.Kind == KindCodexHistory {
			scan := scanSQLite
			switch src.Kind {
			case KindKV:
				scan = scanKV
			case KindCodexHistory:
				scan = scanCodexHistory
			}
			list, err := scan(src)
			if err != nil {
				// 库不存在或结构不认，按「本机没有」处理，不影响其他来源。
				rep.Missing = append(rep.Missing, src.ID)
				continue
			}
			// 数据库来源同样遵守单来源 500 条上限，按最近更新保留。
			if len(list) > maxSessionsPerSource {
				sort.Slice(list, func(i, j int) bool {
					if !list[i].Updated.Equal(list[j].Updated) {
						return list[i].Updated.After(list[j].Updated)
					}
					return list[i].ID < list[j].ID
				})
				list = list[:maxSessionsPerSource]
			}
			for _, s := range list {
				rep.Sessions = append(rep.Sessions, s)
				rep.TotalSize += s.Size
			}
			continue
		}
		// 一个来源可能有多处目录：环境变量指到的、默认的、以及
		// 家目录下同族的多账号目录（见 resolve.go）。
		var files []fileEntry
		found := false
		for _, root := range roots(src) {
			if _, err := os.Stat(root); err != nil {
				continue
			}
			found = true
			list, err := collectFiles(root, src)
			if err != nil {
				return rep, err
			}
			files = append(files, list...)
		}
		if !found {
			rep.Missing = append(rep.Missing, src.ID)
			continue
		}
		sort.Slice(files, func(i, j int) bool {
			return files[i].mod.After(files[j].mod)
		})
		if len(files) > maxSessionsPerSource {
			files = files[:maxSessionsPerSource]
		}
		for _, f := range files {
			h := readHead(f.path, src.Compressed)
			project := h.cwd
			if project == "" {
				project = filepath.Base(filepath.Dir(f.path))
			}
			rep.Sessions = append(rep.Sessions, Session{
				ID:       src.ID + ":" + f.path,
				SourceID: src.ID,
				Source:   src.Label,
				Project:  project,
				Title:    h.title,
				Path:     f.path,
				Size:     f.size,
				Updated:  f.mod,
			})
			rep.TotalSize += f.size
		}
	}
	sort.Slice(rep.Sessions, func(i, j int) bool {
		return rep.Sessions[i].Updated.After(rep.Sessions[j].Updated)
	})
	return rep, nil
}

type fileEntry struct {
	path string
	size int64
	mod  time.Time
}

// collectFiles walks at most Depth levels and keeps files matching Pattern.
func collectFiles(root string, src Source) ([]fileEntry, error) {
	var out []fileEntry
	rootDepth := strings.Count(filepath.Clean(root), string(filepath.Separator))
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 单个目录读不了不影响整体
		}
		if d.IsDir() {
			if strings.Count(filepath.Clean(path), string(filepath.Separator))-rootDepth > src.Depth {
				return filepath.SkipDir
			}
			return nil
		}
		ok, _ := filepath.Match(src.Pattern, d.Name())
		if !ok {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		out = append(out, fileEntry{path: path, size: info.Size(), mod: info.ModTime()})
		return nil
	})
	return out, err
}

// head carries what the first few kilobytes of a transcript reveal.
type head struct {
	cwd   string
	title string
	// titleRank keeps the strongest title seen so far: agents write their
	// own name after the first exchanges, and that beats the first prompt.
	titleRank int
}

// 标题来源的强弱。数字越大越优先。
const (
	rankNone    = 0
	rankPrompt  = 1 // 首条用户消息
	rankAITitle = 2 // 工具生成的标题（WorkBuddy 的 ai-title）
	rankCustom  = 3 // 用户改过的标题（WorkBuddy 的 custom-title）
)

// setTitle keeps the strongest title seen so far.
func (h *head) setTitle(text string, rank int) {
	text = strings.TrimSpace(text)
	if text == "" || rank <= h.titleRank {
		return
	}
	h.title = clip(text, 48)
	h.titleRank = rank
}

// readHead parses up to headBytes looking for cwd and the first user line.
// compressed 表示文件是 zstd 压缩的 jsonl（DeepSeek Harness）。
func readHead(path string, compressed bool) head {
	f, err := os.Open(path)
	if err != nil {
		return head{}
	}
	defer f.Close()

	// 两个来源都套一层长度上限：zstd 解压后的体积不受压缩比约束，
	// 一个几百字节的文件可以解出几个 GB；ReadBytes 要读到换行才停，
	// 单行过长就会一路分配内存。上限取 headBytes 的两倍，够读到
	// cwd 与标题行，又不会让损坏或恶意的文件把进程撑爆。
	var r io.Reader = io.LimitReader(f, headBytes*2)
	if compressed {
		dec, err := zstd.NewReader(f)
		if err != nil {
			return head{}
		}
		defer dec.Close()
		r = io.LimitReader(dec, headBytes*2)
	}
	return readHeadFrom(r)
}

// readHeadFrom 解析一段 jsonl 流，最多读 headBytes。
func readHeadFrom(src io.Reader) head {
	r := bufio.NewReaderSize(src, headBytes)
	var h head
	budget := headBytes
	for budget > 0 {
		line, err := r.ReadBytes('\n')
		budget -= len(line)
		if len(line) > 0 {
			parseHeadLine(bytes.TrimSpace(line), &h)
			// 拿到工具自己写的标题即可停；只有首条提问时继续读，
			// 后面可能还有 ai-title / custom-title。
			if h.cwd != "" && h.titleRank >= rankAITitle {
				break
			}
		}
		if err != nil {
			break
		}
	}
	return h
}

// parseHeadLine pulls cwd and the first real user text out of one JSONL
// line. Unknown shapes are ignored; the list degrades to a file name.
func parseHeadLine(line []byte, h *head) {
	if len(line) == 0 || line[0] != '{' {
		return
	}
	var v any
	if err := json.Unmarshal(line, &v); err != nil {
		return
	}
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if h.cwd == "" {
		if c := findCWD(m, 0); c != "" {
			h.cwd = c
		}
	}
	// WorkBuddy 把工具生成的标题和用户改过的名字写成独立的行：
	//   {"type":"ai-title","aiTitle":"整理目录根节点下的发票文件",...}
	//   {"type":"custom-title","customTitle":"...",...}
	// 这比从首条提问猜要准，本机 232 个 WorkBuddy 会话都有 ai-title。
	// DeepSeek Harness 把标题写在独立的一行，不在会话头里：
	//   {"type":"session/title","seq":9,"data":{"title":"…","source":{…}}}
	// 它的会话头之后还跟着 permission / sandbox / approval 等配置行，
	// 光找首条提问会读空整个窗口，标题行才是正解。
	switch t, _ := m["type"].(string); t {
	case "session/title":
		if data, ok := m["data"].(map[string]any); ok {
			h.setTitle(asString(data["title"]), rankAITitle)
		}
	case "ai-title":
		h.setTitle(asString(m["aiTitle"]), rankAITitle)
	case "custom-title":
		h.setTitle(asString(m["customTitle"]), rankCustom)
	}
	if h.titleRank < rankAITitle {
		if txt := findUserText(m, 0); txt != "" {
			h.setTitle(txt, rankPrompt)
		}
	}
}

// findCWD looks for cwd at the top level or inside payload, which covers
// both Claude (top level) and Codex/pi (payload or message).
func findCWD(m map[string]any, depth int) string {
	if depth > 3 {
		return ""
	}
	if c, ok := m["cwd"].(string); ok && c != "" {
		return c
	}
	for _, key := range []string{"payload", "message"} {
		if sub, ok := m[key].(map[string]any); ok {
			if c := findCWD(sub, depth+1); c != "" {
				return c
			}
		}
	}
	return ""
}

// findUserText walks the object for role:"user" content. It descends into
// message and payload only, which covers Claude, Codex and pi.
func findUserText(m map[string]any, depth int) string {
	if depth > 3 {
		return ""
	}
	if role, _ := m["role"].(string); role == "user" {
		if txt := contentText(m["content"]); txt != "" && !isInjected(txt) {
			return txt
		}
	}
	for _, key := range []string{"message", "payload"} {
		if sub, ok := m[key].(map[string]any); ok {
			if txt := findUserText(sub, depth+1); txt != "" {
				return txt
			}
		}
	}
	return ""
}

// contentText handles both `"content": "…"` and the block form.
func contentText(v any) string {
	switch c := v.(type) {
	case string:
		return c
	case []any:
		for _, item := range c {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if t, ok := block["text"].(string); ok && strings.TrimSpace(t) != "" {
				return t
			}
		}
	}
	return ""
}

// injectedPrefixes are the wrappers tools prepend as a fake user turn.
var injectedPrefixes = []string{
	"<local-command-caveat>",
	"<command-name>",
	"<command-message>",
	"<bash-input>",
	"<user-prompt-submit-hook>",
	// WorkBuddy 的提醒带属性，例如 <system-reminder data-role="user-context">，
	// 所以这里只比对标签开头。
	"<system-reminder",
	"<task-notification>",
}

// isInjected filters the instructions tools prepend as a fake user turn.
func isInjected(txt string) bool {
	t := strings.TrimSpace(txt)
	if t == "" {
		return true
	}
	if strings.HasPrefix(t, "# AGENTS.md") || strings.HasPrefix(t, "# CLAUDE.md") {
		return true
	}
	for _, p := range injectedPrefixes {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	if strings.Contains(t, "<INSTRUCTIONS>") || strings.Contains(t, "<environment_context>") {
		return true
	}
	return false
}

// clip shortens a title on rune boundaries.
func clip(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
