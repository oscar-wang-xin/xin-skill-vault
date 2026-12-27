package sessions

import (
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestScanCodexHistory 用本机实测的 thread_history_1.sqlite 表结构：
// thread_items 里混有 $/quit 控制消息与真实 userMessage，标题须从
// item_json 重建，Path 必须留空以免清理误删数据库。
func TestScanCodexHistory(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "thread_history_1.sqlite")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE thread_items (
			thread_id TEXT NOT NULL, turn_id TEXT NOT NULL, item_id TEXT NOT NULL,
			rollout_ordinal INTEGER NOT NULL, created_at_ms INTEGER NOT NULL,
			item_json TEXT NOT NULL, item_type TEXT NOT NULL DEFAULT '',
			updated_at_ordinal INTEGER NOT NULL DEFAULT 0
		)`,
		// 本机真实样本：$/quit 控制消息不能算会话。
		`INSERT INTO thread_items VALUES ('t-quit','u1','i1',1,1760000000000,
			'{"type":"userMessage","id":"i1","content":[{"type":"text","text":"$/quit","text_elements":[]}]}',
			'userMessage',0)`,
		// 真实会话：首条用户消息给标题，后续消息与 agent 消息不覆盖标题，updated 取最大时间。
		`INSERT INTO thread_items VALUES ('t-real','u2','i2',1,1760000001000,
			'{"type":"userMessage","content":[{"type":"text","text":"  修复登录跳转  \n补充测试"}]}',
			'userMessage',0)`,
		`INSERT INTO thread_items VALUES ('t-real','u2','i3',2,1760000002000,
			'{"type":"userMessage","content":[{"type":"text","text":"第二条消息"}]}',
			'userMessage',0)`,
		`INSERT INTO thread_items VALUES ('t-real','u2','i4',3,1760000003000,
			'{"type":"agentMessage","text":"已修复"}','agentMessage',0)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	src := Source{ID: "codex-tui", Label: "Codex TUI cache", Kind: KindCodexHistory, DBPath: dbPath}
	got, err := scanCodexHistory(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 real session, got %d: %+v", len(got), got)
	}
	s := got[0]
	if s.ID != "codex-tui:t-real" || s.Title != "修复登录跳转" {
		t.Fatalf("unexpected session: %+v", s)
	}
	if s.Path != "" || s.Size != 0 {
		t.Fatalf("database-backed session must not expose a deletable path: %+v", s)
	}
	// 扫描只读 userMessage，updated 取最后一条真实用户消息的时间。
	if s.Updated.UnixMilli() != 1760000002000 {
		t.Fatalf("updated = %d, want 1760000002000", s.Updated.UnixMilli())
	}
}

func TestScanCodexHistoryCapsAt500AndHandlesTruncatedJSON(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "capped.sqlite")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE thread_items (
			thread_id TEXT NOT NULL, created_at_ms INTEGER NOT NULL,
			rollout_ordinal INTEGER NOT NULL, item_type TEXT NOT NULL, item_json TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	// 501 条真实用户消息：按时间保留最新 500 条。
	for i := 0; i < 501; i++ {
		text := "会话"
		if i == 500 {
			// 超长 JSON 会被 substr 截断，回退路径仍要能取到标题。
			text = "截断标题测试"
		}
		item := `{"type":"userMessage","content":[{"type":"text","text":"` + text + `"},{"type":"text","text":"`
		if i == 500 {
			item += strings.Repeat("x", codexHistoryJSONCap*2)
		}
		item += `"}]}`
		if _, err := db.Exec(
			`INSERT INTO thread_items VALUES (?, ?, 1, 'userMessage', ?)`,
			"t-"+strconv.Itoa(i), int64(1760000000000+i), item,
		); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	got, err := scanCodexHistory(Source{ID: "codex-tui", Kind: KindCodexHistory, DBPath: dbPath})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != maxSessionsPerSource {
		t.Fatalf("want %d sessions, got %d", maxSessionsPerSource, len(got))
	}
	if got[0].ID != "codex-tui:t-500" || got[0].Title != "截断标题测试" {
		t.Fatalf("newest truncated item should come first: %+v", got[0])
	}
}

func TestScanCodexHistoryMissingTable(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "old.sqlite")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE other (id TEXT)`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	got, err := scanCodexHistory(Source{ID: "codex-tui", Kind: KindCodexHistory, DBPath: dbPath})
	if err != nil || len(got) != 0 {
		t.Fatalf("missing table should yield empty list, got %d, err=%v", len(got), err)
	}
}
