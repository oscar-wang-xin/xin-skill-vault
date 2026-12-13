package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeJSONL(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := ""
	for _, l := range lines {
		body += l + "\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanReadsClaudeShape(t *testing.T) {
	root := t.TempDir()
	writeJSONL(t, filepath.Join(root, "D--Workspace-alma-app-xin-crm", "a.jsonl"),
		`{"type":"last-prompt","sessionId":"a"}`,
		`{"type":"user","cwd":"D:\\Workspace\\alma\\app\\xin-crm","message":{"role":"user","content":[{"type":"text","text":"关于合同三层模型，我理解是报价→订单→发货三个层级"}]}}`,
	)
	rep, err := Scan([]Source{{ID: "claude", Label: "Claude Code", Root: root, Pattern: "*.jsonl", Depth: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(rep.Sessions))
	}
	s := rep.Sessions[0]
	if s.Project != `D:\Workspace\alma\app\xin-crm` {
		t.Fatalf("Project = %q (cwd must win over the encoded folder name)", s.Project)
	}
	if !strings.HasPrefix(s.Title, "关于合同三层模型") {
		t.Fatalf("Title = %q", s.Title)
	}
	if s.Size == 0 {
		t.Fatal("Size must be filled")
	}
}

func TestScanReadsPiShape(t *testing.T) {
	root := t.TempDir()
	writeJSONL(t, filepath.Join(root, "--D--Workspace--", "2026-11-20T05-27-24-413Z_01a1f76c.jsonl"),
		`{"type":"session","version":3,"id":"x","timestamp":"2026-11-20T05:27:24.413Z","cwd":"D:\\Workspace\\cc-gui\\app"}`,
		`{"type":"message","role":"user","content":[{"type":"text","text":"创建目录 xin-skill-vault"}]}`,
	)
	rep, err := Scan([]Source{{ID: "pi", Label: "pi", Root: root, Pattern: "*.jsonl", Depth: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sessions) != 1 {
		t.Fatalf("got %d sessions", len(rep.Sessions))
	}
	if rep.Sessions[0].Project != `D:\Workspace\cc-gui\app` {
		t.Fatalf("Project = %q", rep.Sessions[0].Project)
	}
	if rep.Sessions[0].Title != "创建目录 xin-skill-vault" {
		t.Fatalf("Title = %q", rep.Sessions[0].Title)
	}
}

func TestScanReadsCodexShapeAndSkipsInjected(t *testing.T) {
	root := t.TempDir()
	writeJSONL(t, filepath.Join(root, "2026", "11", "24", "rollout-2026-11-24T21-24-06-x.jsonl"),
		`{"timestamp":"2026-11-24T13:24:07Z","type":"session_meta","payload":{"session_id":"x","cwd":"D:\\Workspace\\codex\\app","base_instructions":{"text":"You are Codex"}}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"# AGENTS.md instructions\n\n<INSTRUCTIONS>..."}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"把这周的 git 提交做成一页带图表的周报"}]}}`,
	)
	rep, err := Scan([]Source{{ID: "codex", Label: "Codex", Root: root, Pattern: "rollout-*.jsonl", Depth: 4}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sessions) != 1 {
		t.Fatalf("got %d sessions", len(rep.Sessions))
	}
	s := rep.Sessions[0]
	if s.Project != `D:\Workspace\codex\app` {
		t.Fatalf("Project = %q", s.Project)
	}
	if s.Title != "把这周的 git 提交做成一页带图表的周报" {
		t.Fatalf("Title = %q (the AGENTS.md turn must be skipped)", s.Title)
	}
}

// WorkBuddy 把标题写成独立的行，工具生成的名字比首条提问更贴切。
func TestScanPrefersAgentTitleLine(t *testing.T) {
	root := t.TempDir()
	writeJSONL(t, filepath.Join(root, "p", "a.jsonl"),
		`{"type":"user","cwd":"D:\\Workspace\\x","message":{"role":"user","content":[{"type":"text","text":"随便问一句"}]}}`,
		`{"type":"ai-title","aiTitle":"整理目录根节点下的发票文件","cwd":"D:/Workspace/x"}`,
	)
	rep, err := Scan([]Source{{ID: "wb", Label: "WorkBuddy", Root: root, Pattern: "*.jsonl", Depth: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sessions) != 1 {
		t.Fatalf("got %d sessions", len(rep.Sessions))
	}
	if got := rep.Sessions[0].Title; got != "整理目录根节点下的发票文件" {
		t.Fatalf("Title = %q, want the ai-title", got)
	}
}

// DeepSeek Harness 的标题在会话头之后的一串配置行里才出现。
func TestReadHeadReadsHarnessSessionTitle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	body := strings.Join([]string{
		`{"type":"session","version":4,"id":"s1","cwd":"D:/w","origin":"subagent"}`,
		`{"type":"permission/preset","seq":0,"data":{"preset":"workspace-write"}}`,
		`{"type":"sandbox/mode","seq":1,"data":{"mode":"workspace-write"}}`,
		`{"type":"approval/policy","seq":2,"data":{"policy":"ask"}}`,
		`{"type":"session/title","seq":9,"data":{"title":"Side: New thread","source":{"kind":"user"}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := readHead(path, false)
	if got.cwd != "D:/w" {
		t.Fatalf("cwd = %q", got.cwd)
	}
	if got.title != "Side: New thread" {
		t.Fatalf("title = %q, want the harness title line", got.title)
	}
}

func TestScanPrefersCustomTitleOverAITitle(t *testing.T) {
	root := t.TempDir()
	writeJSONL(t, filepath.Join(root, "p", "a.jsonl"),
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"问一句"}]}}`,
		`{"type":"ai-title","aiTitle":"机器取的名字"}`,
		`{"type":"custom-title","customTitle":"我自己改的名字"}`,
	)
	rep, err := Scan([]Source{{ID: "wb", Label: "WorkBuddy", Root: root, Pattern: "*.jsonl", Depth: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if got := rep.Sessions[0].Title; got != "我自己改的名字" {
		t.Fatalf("Title = %q, want the custom title", got)
	}
}

func TestScanReportsMissingSource(t *testing.T) {
	rep, err := Scan([]Source{{ID: "nope", Label: "Nope", Root: filepath.Join(t.TempDir(), "absent"), Pattern: "*.jsonl", Depth: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Missing) != 1 || rep.Missing[0] != "nope" {
		t.Fatalf("Missing = %v", rep.Missing)
	}
}

func TestClipKeepsRunes(t *testing.T) {
	got := clip("合同三层模型报价订单发货", 4)
	if got != "合同三层…" {
		t.Fatalf("clip = %q", got)
	}
}
