package mcpserver

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	home := t.TempDir()
	skills := filepath.Join(home, ".xin", "skills")
	prompts := filepath.Join(home, ".xin", "prompts")
	mustDir(t, filepath.Join(skills, "alpha"))
	mustDir(t, filepath.Join(skills, "beta"))
	mustDir(t, filepath.Join(skills, ".disabled", "gamma"))
	mustDir(t, filepath.Join(prompts, "写作"))

	// 技能：alpha、beta 启用，gamma 在 .disabled（仅 all 可见）。
	mustWrite(t, filepath.Join(skills, "alpha", "SKILL.md"),
		"---\nname: alpha\ndescription: 一个用于测试的技能\nversion: 1.0.0\ntags: [测试, 写作]\n---\n\n用 alpha 处理写作任务。\n")
	mustWrite(t, filepath.Join(skills, "alpha", "reference.md"), "参考文件\n")
	mustWrite(t, filepath.Join(skills, "beta", "SKILL.md"),
		"---\nname: beta\ndescription: 另一个技能\nversion: 2.0.0\ntags: [测试]\n---\n\nbeta 正文。\n")
	mustWrite(t, filepath.Join(skills, "beta", "extra.txt"), "extra\n")
	mustWrite(t, filepath.Join(skills, ".disabled", "gamma", "SKILL.md"),
		"---\nname: gamma\ndescription: 已停用\n---\n\ngamma 正文。\n")

	// 提示词：一条两版，v2 置顶；另一条无 frontmatter 在根目录。
	mustWrite(t, filepath.Join(prompts, "写作", "p1-v1.md"),
		"---\nid: p1\ntitle: 周报模板\ncategory: 写作\ntags: [办公, 周报]\nversion: 1\n---\n\n第一版正文\n")
	mustWrite(t, filepath.Join(prompts, "写作", "p1-v2.md"),
		"---\nid: p1\ntitle: 周报模板\ncategory: 写作\ntags: [办公, 周报]\nversion: 2\npinned: true\n---\n\n第二版置顶正文\n")
	mustWrite(t, filepath.Join(prompts, "root-note.md"), "根目录的提示词正文\n")

	srv, err := New(Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	return srv, home
}

func mustDir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, p, content string) {
	t.Helper()
	mustDir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// rpc 走完整 stdio 帧处理，保证「stdout 只有合法 JSON 帧」这条也被测到。
func rpc(t *testing.T, s *Server, method string, params any) map[string]any {
	t.Helper()
	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		req["params"] = params
	}
	frame, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := s.Serve(bytes.NewReader(append(frame, '\n')), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("stdout 应只有 1 行 JSON，实际 %d 行: %q", len(lines), out.String())
	}
	var resp map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
		t.Fatalf("stdout 不是合法 JSON: %v: %q", err, lines[0])
	}
	return resp
}

// call 返回工具结果里的 JSON 文本块，并断言 isError 与预期一致。
func call(t *testing.T, s *Server, name string, args map[string]any, wantErr bool) map[string]any {
	t.Helper()
	resp := rpc(t, s, methodToolsCall, map[string]any{"name": name, "arguments": args})
	if resp["error"] != nil {
		t.Fatalf("protocol error: %v", resp["error"])
	}
	result := resp["result"].(map[string]any)
	gotErr, _ := result["isError"].(bool)
	if gotErr != wantErr {
		t.Fatalf("isError = %v, want %v; result=%v", gotErr, wantErr, result)
	}
	content := result["content"].([]any)
	text := content[0].(map[string]any)["text"].(string)
	var data map[string]any
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		t.Fatalf("tool text 不是 JSON: %v: %q", err, text)
	}
	return data
}

func TestInitializeNegotiatesVersion(t *testing.T) {
	s, _ := newTestServer(t)
	resp := rpc(t, s, methodInitialize, map[string]any{"protocolVersion": "2025-03-26"})
	result := resp["result"].(map[string]any)
	if result["protocolVersion"] != "2025-03-26" {
		t.Fatalf("version = %v", result["protocolVersion"])
	}
	info := result["serverInfo"].(map[string]any)
	if info["name"] != serverName {
		t.Fatalf("serverInfo = %v", info)
	}
	// 未知版本回落到支持的最新版。
	resp = rpc(t, s, methodInitialize, map[string]any{"protocolVersion": "1999-01-01"})
	if resp["result"].(map[string]any)["protocolVersion"] != protocolVersion {
		t.Fatalf("unknown version should fall back")
	}
}

func TestToolsListReturnsSevenReadOnlyTools(t *testing.T) {
	s, _ := newTestServer(t)
	resp := rpc(t, s, methodToolsList, nil)
	result := resp["result"].(map[string]any)
	tools := result["tools"].([]any)
	if len(tools) != 7 {
		t.Fatalf("tools = %d, want 7", len(tools))
	}
	want := map[string]bool{
		"list_skills": true, "search_skills": true, "get_skill": true,
		"list_prompts": true, "search_prompts": true, "get_prompt": true,
		"list_agents": true,
	}
	for _, raw := range tools {
		tool := raw.(map[string]any)
		name := tool["name"].(string)
		if !want[name] {
			t.Fatalf("unexpected tool %q", name)
		}
		if tool["description"] == "" || tool["inputSchema"] == nil {
			t.Fatalf("tool %q missing description or schema", name)
		}
		delete(want, name)
	}
	if len(want) > 0 {
		t.Fatalf("missing tools: %v", want)
	}
}

func TestUnsupportedMethodReturnsErrorNotSilence(t *testing.T) {
	s, _ := newTestServer(t)
	resp := rpc(t, s, "resources/list", nil)
	errObj := resp["error"].(map[string]any)
	if errObj["code"].(float64) != codeMethodNotFound {
		t.Fatalf("error = %v", errObj)
	}
}

func TestNotificationsGetNoResponse(t *testing.T) {
	s, _ := newTestServer(t)
	frame := `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	var out bytes.Buffer
	if err := s.Serve(strings.NewReader(frame+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("notification should produce no output, got %q", out.String())
	}
}

func TestListSkillsStatusAndTag(t *testing.T) {
	s, _ := newTestServer(t)
	data := call(t, s, "list_skills", map[string]any{}, false)
	if data["total"].(float64) != 2 {
		t.Fatalf("default enabled total = %v, want 2", data["total"])
	}
	data = call(t, s, "list_skills", map[string]any{"status": "all"}, false)
	if data["total"].(float64) != 3 {
		t.Fatalf("all total = %v, want 3", data["total"])
	}
	data = call(t, s, "list_skills", map[string]any{"status": "all", "tag": "测试"}, false)
	if data["total"].(float64) != 2 {
		t.Fatalf("tagged total = %v, want 2", data["total"])
	}
	data = call(t, s, "list_skills", map[string]any{"status": "bogus"}, true)
	if !strings.Contains(data["error"].(string), "E_INVALID_ARG") {
		t.Fatalf("error = %v", data["error"])
	}
}

func TestSearchSkillsAndSnippet(t *testing.T) {
	s, _ := newTestServer(t)
	data := call(t, s, "search_skills", map[string]any{"query": "写作"}, false)
	if data["total"].(float64) < 1 {
		t.Fatalf("expected hits, got %v", data)
	}
	items := data["items"].([]any)
	first := items[0].(map[string]any)
	if first["slug"] != "alpha" {
		t.Fatalf("top hit = %v, want alpha (name match weights higher)", first["slug"])
	}
	if first["snippet"] == "" {
		t.Fatal("snippet should be present")
	}
	// 不存在的词返回空数组，不是错误。
	data = call(t, s, "search_skills", map[string]any{"query": "不存在的关键词xyz"}, false)
	if data["total"].(float64) != 0 || len(data["items"].([]any)) != 0 {
		t.Fatalf("empty search should return [], got %v", data)
	}
	// 缺 query 报参数错误。
	data = call(t, s, "search_skills", map[string]any{}, true)
	if !strings.Contains(data["error"].(string), "E_INVALID_ARG") {
		t.Fatalf("error = %v", data["error"])
	}
}

func TestGetSkillAndPathSafety(t *testing.T) {
	s, home := newTestServer(t)
	data := call(t, s, "get_skill", map[string]any{"slug": "alpha"}, false)
	if data["content"] == nil || !strings.Contains(data["content"].(string), "用 alpha 处理写作任务") {
		t.Fatalf("content missing: %v", data["content"])
	}
	if strings.Contains(data["path"].(string), home) {
		t.Fatalf("home path leaked: %v", data["path"])
	}
	files := data["files"].([]any)
	if len(files) < 2 {
		t.Fatalf("files = %v", files)
	}
	// 路径逃逸一律 E_INVALID_ARG / E_NOT_FOUND，不能读到库外文件。
	for _, bad := range []string{"../", "..\\", "C:\\Windows", `\\server\share`, ".hidden"} {
		res := call(t, s, "get_skill", map[string]any{"slug": bad}, true)
		if !strings.Contains(res["error"].(string), "E_INVALID_ARG") {
			t.Fatalf("bad slug %q got %v", bad, res["error"])
		}
	}
	res := call(t, s, "get_skill", map[string]any{"slug": "not-exist"}, true)
	if !strings.Contains(res["error"].(string), "E_NOT_FOUND") {
		t.Fatalf("error = %v", res["error"])
	}
}

func TestListAndSearchPrompts(t *testing.T) {
	s, _ := newTestServer(t)
	data := call(t, s, "list_prompts", map[string]any{}, false)
	if data["total"].(float64) != 2 {
		t.Fatalf("total = %v, want 2", data["total"])
	}
	items := data["items"].([]any)
	first := items[0].(map[string]any)
	if first["id"] != "p1" || first["version"].(float64) != 2 || first["pinned"] != true {
		t.Fatalf("pinned display version wrong: %v", first)
	}
	if _, ok := first["body"]; ok {
		t.Fatal("list_prompts must not include body")
	}
	data = call(t, s, "list_prompts", map[string]any{"category": "写作"}, false)
	if data["total"].(float64) != 1 {
		t.Fatalf("category filter = %v", data["total"])
	}
	data = call(t, s, "search_prompts", map[string]any{"query": "置顶正文"}, false)
	if data["total"].(float64) != 1 {
		t.Fatalf("search prompts = %v", data)
	}
	data = call(t, s, "search_prompts", map[string]any{"query": "不存在xyz"}, false)
	if data["total"].(float64) != 0 {
		t.Fatalf("empty search = %v", data)
	}
	data = call(t, s, "search_prompts", map[string]any{}, true)
	if !strings.Contains(data["error"].(string), "E_INVALID_ARG") {
		t.Fatalf("error = %v", data["error"])
	}
}

func TestGetPromptPinnedVersionAndLookup(t *testing.T) {
	s, _ := newTestServer(t)
	data := call(t, s, "get_prompt", map[string]any{"id": "p1"}, false)
	if !strings.Contains(data["body"].(string), "第二版置顶正文") {
		t.Fatalf("pinned version not returned: %v", data["body"])
	}
	data = call(t, s, "get_prompt", map[string]any{"title": "周报模板"}, false)
	if data["id"] != "p1" {
		t.Fatalf("title lookup = %v", data["id"])
	}
	data = call(t, s, "get_prompt", map[string]any{"title": "周报模板", "category": "不存在的分类"}, true)
	if !strings.Contains(data["error"].(string), "E_NOT_FOUND") {
		t.Fatalf("error = %v", data["error"])
	}
	data = call(t, s, "get_prompt", map[string]any{}, true)
	if !strings.Contains(data["error"].(string), "E_INVALID_ARG") {
		t.Fatalf("error = %v", data["error"])
	}
	// 根目录无 frontmatter 的提示词，分类回退为「未分类」。
	data = call(t, s, "get_prompt", map[string]any{"title": "root-note"}, false)
	if data["category"] != "未分类" {
		t.Fatalf("root category = %v", data["category"])
	}
}

func TestListAgentsStaticOnly(t *testing.T) {
	s, home := newTestServer(t)
	data := call(t, s, "list_agents", map[string]any{}, false)
	if data["total"].(float64) < 10 {
		t.Fatalf("agents too few: %v", data["total"])
	}
	raw, _ := json.Marshal(data)
	if strings.Contains(string(raw), home) {
		t.Fatal("list_agents leaked home path")
	}
}

func TestSymlinkSkillIsNotFollowed(t *testing.T) {
	s, home := newTestServer(t)
	// 在技能库下放一个指向库外的链接；不应出现在列表里。
	outside := t.TempDir()
	mustWrite(t, filepath.Join(outside, "SKILL.md"), "---\nname: outside\n---\n\nsecret\n")
	_ = os.Symlink(outside, filepath.Join(home, ".xin", "skills", "linked-outside"))

	data := call(t, s, "list_skills", map[string]any{"status": "all"}, false)
	for _, raw := range data["items"].([]any) {
		item := raw.(map[string]any)
		if item["slug"] == "linked-outside" {
			t.Fatal("symlink skill should not be enumerated")
		}
	}
}

func TestNoFilelockImport(t *testing.T) {
	// 防止后来者「顺手」让 MCP 依赖主程序的独占锁：直接扫描源码 import。
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		raw, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"xinskillvault/internal/filelock"`) || strings.Contains(string(raw), `"database/sql"`) {
			t.Fatalf("%s must not import filelock or database/sql", e.Name())
		}
	}
}
