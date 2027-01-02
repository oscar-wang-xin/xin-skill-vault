package sessions

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // 只读驱动

	"xinskillvault/internal/fsx"
)

// scanSQLite reads a tool's own session index.
//
// WorkBuddy writes 342 rows into workbuddy.db:sessions, 180 of them alive
// and 179 titled. The transcripts under projects/ are execution logs: their
// first few hundred kilobytes are injected reminders and summaries, so head
// parsing produced empty titles for 321 of 325 files. The index has the
// answer already, so use it.
//
// Every query aliases its columns to id/cwd/title/created/updated, which
// keeps one scanner for all indexes even when the underlying schema differs.
func scanSQLite(src Source) ([]Session, error) {
	db, err := openReadOnly(src.DBPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	root := ""
	if src.Root != "" {
		if root, err = fsx.ExpandHome(src.Root); err != nil {
			return nil, err
		}
	}

	rows, err := db.Query(src.Query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	idx := make(map[string]int, len(cols))
	for i, c := range cols {
		idx[strings.ToLower(c)] = i
	}
	get := func(vals []any, name string) any {
		if i, ok := idx[name]; ok && i < len(vals) {
			return vals[i]
		}
		return nil
	}

	out := make([]Session, 0, 128)
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			continue
		}

		id := asString(get(vals, "id"))
		cwd := asString(get(vals, "cwd"))
		title := asString(get(vals, "title"))
		updated := parseTime(get(vals, "updated"), src.TimeLayout)

		path := ""
		var size int64
		if root != "" && cwd != "" && id != "" {
			path = filepath.Join(root, encodeCwd(cwd), id+".jsonl")
			if fi, statErr := os.Stat(path); statErr == nil {
				size = fi.Size()
			}
		}
		key := path
		if key == "" {
			key = id
		}
		out = append(out, Session{
			ID:       src.ID + ":" + key,
			SourceID: src.ID,
			Source:   src.Label,
			Project:  cwd,
			Title:    clip(strings.TrimSpace(title), 48),
			Path:     path,
			Size:     size,
			Updated:  updated,
		})
	}
	return out, rows.Err()
}

// scanKV reads rows whose value is a JSON document, as Cursor does in
// VS Code's state.vscdb.
func scanKV(src Source) ([]Session, error) {
	db, err := openReadOnly(src.DBPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(src.Query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Session
	for rows.Next() {
		var key string
		var raw any
		if err := rows.Scan(&key, &raw); err != nil {
			continue
		}
		var doc struct {
			Name          string `json:"name"`
			Subtitle      string `json:"subtitle"`
			CreatedAt     int64  `json:"createdAt"`
			LastUpdatedAt int64  `json:"lastUpdatedAt"`
		}
		if err := json.Unmarshal(asBytes(raw), &doc); err != nil {
			continue
		}
		title := strings.TrimSpace(doc.Name)
		if title == "" {
			title = strings.TrimSpace(doc.Subtitle)
		}
		updated := doc.LastUpdatedAt
		if updated == 0 {
			updated = doc.CreatedAt
		}
		// 没有标题也没有时间的行是空壳，不列。
		if title == "" && updated == 0 {
			continue
		}
		id := strings.TrimPrefix(key, "composerData:")
		out = append(out, Session{
			ID:       src.ID + ":" + id,
			SourceID: src.ID,
			Source:   src.Label,
			Title:    clip(title, 48),
			Updated:  time.UnixMilli(updated),
		})
	}
	return out, rows.Err()
}

// openReadOnly opens a SQLite file without ever writing to it. The
// busy_timeout lets a running application hold its lock for a moment
// instead of failing the scan outright.
func openReadOnly(path string) (*sql.DB, error) {
	p, err := fsx.ExpandHome(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(p); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+p+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	}
	return ""
}

func asBytes(v any) []byte {
	switch t := v.(type) {
	case []byte:
		return t
	case string:
		return []byte(t)
	}
	return nil
}

// parseTime reads the timestamp column. WorkBuddy stores unix milliseconds,
// Cherry Studio stores ISO 8601 strings.
func parseTime(v any, layout string) time.Time {
	if layout == "iso" {
		if s := strings.TrimSpace(asString(v)); s != "" {
			if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return t
			}
		}
		return time.Time{}
	}
	switch n := v.(type) {
	case int64:
		return time.UnixMilli(n)
	case int:
		return time.UnixMilli(int64(n))
	case float64:
		return time.UnixMilli(int64(n))
	}
	return time.Time{}
}

// encodeCwd maps "D:/Workspace/x" to WorkBuddy's folder name "d-Workspace-x":
// the drive letter is lowercased, the colon dropped and separators become
// dashes, while the rest keeps its case.
func encodeCwd(cwd string) string {
	// cwd 来自 WorkBuddy 的数据（可能是 Windows 路径），不依赖宿主系统的分隔符：
	// filepath.ToSlash 在非 Windows 上是空操作，Linux 上跑测试时反斜杠会留下来。
	s := strings.ReplaceAll(strings.TrimSpace(cwd), `\`, "/")
	if len(s) >= 2 && s[1] == ':' {
		s = strings.ToLower(s[:1]) + s[2:]
	}
	s = strings.TrimPrefix(s, "/")
	return strings.ReplaceAll(s, "/", "-")
}
