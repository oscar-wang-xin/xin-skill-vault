package sessions

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestEncodeCwd(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		// 盘符小写、去掉冒号、分隔符变短横，其余保持原样。
		{`D:/Workspace/workbuddy/开发`, "d-Workspace-workbuddy-开发"},
		{`D:\Workspace\xin-workbuddy`, "d-Workspace-xin-workbuddy"},
		{`C:/App`, "c-App"},
		{`  D:/trim  `, "d-trim"},
	}
	for _, c := range cases {
		if got := encodeCwd(c.in); got != c.want {
			t.Errorf("encodeCwd(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// cherrySource mirrors the real Cherry Studio query: ISO timestamps, no cwd,
// no transcript file.
func cherrySource(dbPath string) Source {
	return Source{
		ID:         "cherry",
		Label:      "Cherry Studio",
		Kind:       KindSQLite,
		DBPath:     dbPath,
		TimeLayout: "iso",
		Query: `SELECT id AS id, '' AS cwd,
       COALESCE(NULLIF(name, ''), description, '') AS title,
       created_at AS created, updated_at AS updated
FROM sessions
ORDER BY updated_at DESC`,
	}
}

func TestScanSQLiteReadsAliasedColumns(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "agents.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmts := []string{
		`CREATE TABLE sessions (id TEXT, name TEXT, description TEXT, created_at TEXT, updated_at TEXT)`,
		`INSERT INTO sessions VALUES ('s1', 'Cherry Assistant', '', '2026-07-27T08:30:24.274Z', '2026-07-28T09:00:00.000Z')`,
		`INSERT INTO sessions VALUES ('s2', '', '描述兜底', '2026-07-01T00:00:00.000Z', '2026-07-02T00:00:00.000Z')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}

	got, err := scanSQLite(cherrySource(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d sessions, want 2", len(got))
	}
	// ORDER BY updated_at DESC：s1 在前。
	if got[0].Title != "Cherry Assistant" {
		t.Fatalf("title = %q", got[0].Title)
	}
	if got[0].Updated.IsZero() {
		t.Fatal("ISO timestamp was not parsed")
	}
	if got[0].Path != "" {
		t.Fatalf("a source without Root must not invent a path, got %q", got[0].Path)
	}
	// 名称为空时用 description 兜底。
	if got[1].Title != "描述兜底" {
		t.Fatalf("fallback title = %q", got[1].Title)
	}
}

func cursorSource(dbPath string) Source {
	return Source{
		ID:     "cursor",
		Label:  "Cursor",
		Kind:   KindKV,
		DBPath: dbPath,
		Query:  `SELECT key, value FROM cursorDiskKV WHERE key LIKE 'composerData:%'`,
	}
}

func TestScanKVReadsCursorComposer(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "state.vscdb")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE cursorDiskKV (key TEXT PRIMARY KEY, value BLOB)`); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO cursorDiskKV (key, value) VALUES (?, ?)`
	rows := [][2]any{
		{"composerData:abc", []byte(`{"composerId":"abc","name":"重构登录","createdAt":1700000000000,"lastUpdatedAt":1700000001000}`)},
		{"composerData:empty", []byte(`{"name":"","createdAt":0}`)},
		{"bubbleId:abc:x", []byte(`{"text":"not a composer"}`)},
	}
	for _, r := range rows {
		if _, err := db.Exec(insert, r[0], r[1]); err != nil {
			t.Fatal(err)
		}
	}

	got, err := scanKV(cursorSource(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	// 空壳被丢弃，bubble 行不匹配 LIKE。
	if len(got) != 1 {
		t.Fatalf("got %d sessions, want 1: %+v", len(got), got)
	}
	if got[0].Title != "重构登录" {
		t.Fatalf("title = %q", got[0].Title)
	}
	if got[0].Updated.UnixMilli() != 1700000001000 {
		t.Fatalf("updated = %v, want lastUpdatedAt", got[0].Updated)
	}
	if got[0].Path != "" {
		t.Fatalf("kv sessions have no file, got %q", got[0].Path)
	}
}

func TestParseTimeLayouts(t *testing.T) {
	if got := parseTime(int64(1700000000000), ""); got.UnixMilli() != 1700000000000 {
		t.Fatalf("unix-ms = %v", got)
	}
	if got := parseTime("2026-07-27T08:30:24.274Z", "iso"); got.IsZero() {
		t.Fatal("iso layout failed")
	}
	if got := parseTime("not a time", "iso"); !got.IsZero() {
		t.Fatalf("bad iso should be zero, got %v", got)
	}
	if got := parseTime(nil, ""); !got.IsZero() {
		t.Fatalf("nil should be zero, got %v", got)
	}
}
