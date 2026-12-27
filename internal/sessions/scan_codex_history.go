package sessions

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// codexHistoryJSONCap 是重建标题所需的最大单条 item_json 字节数；
// 工具输出等大字段常被截断，但首段用户文本在其开头。
const codexHistoryJSONCap = 8192

// scanCodexHistory 读取 Codex TUI 投影缓存 thread_history_1.sqlite 中的会话。
//
// thread_items.item_json 里混有真实用户消息与 $/ 控制消息（实测到 $/quit），
// 只有真实用户消息才用来重建标题。Path 刻意留空：这些会话存在数据库里，
// 不能让清理流程把整个 SQLite 数据库移进回收站。
func scanCodexHistory(src Source) ([]Session, error) {
	db, err := openReadOnly(src.DBPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var hasTable int
	if err := db.QueryRow(
		"SELECT count(*) FROM sqlite_master WHERE type='table' AND name='thread_items'",
	).Scan(&hasTable); err != nil || hasTable == 0 {
		return []Session{}, nil
	}

	// 只取 userMessage 且截断单条 JSON：标题来自首段用户文本，
	// 避免把大量 agent 工具输出完整读进内存。
	rows, err := db.Query(
		"SELECT thread_id, created_at_ms, substr(item_json, 1, ?) FROM thread_items "+
			"WHERE item_type = 'userMessage' ORDER BY thread_id, created_at_ms, rollout_ordinal",
		codexHistoryJSONCap,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type acc struct {
		title   string
		updated int64
	}
	byThread := map[string]*acc{}
	for rows.Next() {
		var threadID, raw string
		var created int64
		if err := rows.Scan(&threadID, &created, &raw); err != nil {
			continue
		}
		a := byThread[threadID]
		if a == nil {
			a = &acc{}
			byThread[threadID] = a
		}
		if created > a.updated {
			a.updated = created
		}
		if a.title != "" {
			continue
		}
		text := codexUserText(raw)
		if text == "" || strings.HasPrefix(text, "$/") {
			continue
		}
		a.title = firstNonEmptyLine(text)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(byThread))
	for id, a := range byThread {
		// 只有控制消息的 thread 不算真实会话。
		if a.title == "" {
			continue
		}
		keys = append(keys, id)
	}
	// 与文件型来源一致，按最近更新时间保留前 maxSessionsPerSource 条。
	sort.Slice(keys, func(i, j int) bool {
		if byThread[keys[i]].updated != byThread[keys[j]].updated {
			return byThread[keys[i]].updated > byThread[keys[j]].updated
		}
		return keys[i] < keys[j]
	})
	if len(keys) > maxSessionsPerSource {
		keys = keys[:maxSessionsPerSource]
	}

	out := make([]Session, 0, len(keys))
	for _, id := range keys {
		a := byThread[id]
		out = append(out, Session{
			ID:       src.ID + ":" + id,
			SourceID: src.ID,
			Source:   src.Label,
			Title:    clip(a.title, 48),
			Path:     "",
			Size:     0,
			Updated:  time.UnixMilli(a.updated),
		})
	}
	return out, nil
}

// codexUserText 从 userMessage 的 item_json 中取出首段文本。
func codexUserText(raw string) string {
	var v struct {
		Text    string `json:"text"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(raw), &v); err == nil {
		for _, c := range v.Content {
			if c.Type == "text" && c.Text != "" {
				return c.Text
			}
		}
		return v.Text
	}
	// item_json 被截断时整体解析会失败；回退提取首个 "text":"..." 片段。
	const marker = `"text":"`
	i := strings.Index(raw, marker)
	if i < 0 {
		return ""
	}
	rest := raw[i+len(marker):]
	var b strings.Builder
	for j := 0; j < len(rest); j++ {
		if rest[j] == '\\' && j+1 < len(rest) {
			switch rest[j+1] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(rest[j+1])
			}
			j++
			continue
		}
		if rest[j] == '"' {
			return b.String()
		}
		b.WriteByte(rest[j])
	}
	return b.String()
}

func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}
