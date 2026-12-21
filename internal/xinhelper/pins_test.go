package xinhelper

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func openPinTestDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "pins.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.Exec(`CREATE TABLE prompt_pins (prompt_id TEXT PRIMARY KEY, created_at TEXT NOT NULL)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	return conn
}

func TestSetPromptPinAndLoad(t *testing.T) {
	conn := openPinTestDB(t)

	if got := LoadPromptPins(conn); len(got) != 0 {
		t.Fatalf("空表应没有置顶：%v", got)
	}

	if err := SetPromptPin(conn, "p_1", true); err != nil {
		t.Fatalf("SetPromptPin(true): %v", err)
	}
	pins := LoadPromptPins(conn)
	if pins["p_1"] == "" {
		t.Fatalf("置顶后应读得到时间戳：%v", pins)
	}

	// 再多置顶一条：两条同时置顶（与主程序一致）
	if err := SetPromptPin(conn, "p_2", true); err != nil {
		t.Fatalf("SetPromptPin(p_2): %v", err)
	}
	if got := LoadPromptPins(conn); len(got) != 2 {
		t.Fatalf("应同时置顶两条：%v", got)
	}

	if err := SetPromptPin(conn, "p_1", false); err != nil {
		t.Fatalf("SetPromptPin(false): %v", err)
	}
	if _, ok := LoadPromptPins(conn)["p_1"]; ok {
		t.Fatalf("取消置顶后不应还有 p_1")
	}
}

func TestLoadPromptPinsWithoutTable(t *testing.T) {
	conn, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer conn.Close()
	// 表不存在：返回空 map，不 panic
	if got := LoadPromptPins(conn); len(got) != 0 {
		t.Fatalf("没有表时应返回空：%v", got)
	}
	if got := LoadPromptPins(nil); len(got) != 0 {
		t.Fatalf("nil 连接应返回空：%v", got)
	}
}
