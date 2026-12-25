package mcpserver

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// P0-1：超 200KB 的 SKILL.md 经 get_skill 返回时，外层 JSON 与 content[0].text
// 都必须是合法 JSON，且带 truncated 标志（不能再按字节硬切转义字符串）。
func TestGetSkillLargeContentReturnsValidJSON(t *testing.T) {
	home := t.TempDir()
	large := strings.Repeat(`中文"引号\反斜杠`+"\n", 12000) // 约 270KB，含转义字符与多字节字符
	mustWrite(t, filepath.Join(home, ".xin", "skills", "huge", "SKILL.md"),
		"---\nname: huge\ndescription: 大文件\nversion: 1.0.0\n---\n\n"+large)

	s, err := New(Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	resp := rpc(t, s, methodToolsCall, map[string]any{
		"name":      "get_skill",
		"arguments": map[string]any{"slug": "huge"},
	})
	if resp["error"] != nil {
		t.Fatalf("get_skill error = %v", resp["error"])
	}
	result := resp["result"].(map[string]any)
	contents := result["content"].([]any)
	if len(contents) != 1 {
		t.Fatalf("content len = %d", len(contents))
	}
	text := contents[0].(map[string]any)["text"].(string)
	if len(text) > maxResponseBytes {
		t.Fatalf("response text length = %d > %d", len(text), maxResponseBytes)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(text), &body); err != nil {
		t.Fatalf("content[0].text is not valid JSON: %v", err)
	}
	if body["truncated"] != true {
		t.Fatalf("expected truncated=true, got %v", body["truncated"])
	}
	content, ok := body["content"].(string)
	if !ok || len(content) >= len(large) || len(content) == 0 {
		t.Fatalf("content was not structurally truncated: len=%d, original=%d", len(content), len(large))
	}
	if !json.Valid([]byte(text)) {
		t.Fatal("outer text is not valid JSON")
	}
}

// P0-1：列表型响应超限时按条目裁剪，仍保留 total 且输出合法 JSON。
func TestListSkillsTruncatesStructurally(t *testing.T) {
	home := t.TempDir()
	for i := 0; i < 120; i++ {
		mustWrite(t, filepath.Join(home, ".xin", "skills", fmt.Sprintf("skill-%03d", i), "SKILL.md"),
			fmt.Sprintf("---\nname: s%d\ndescription: %s\n---\n\n正文\n", i, strings.Repeat("描述", 300)))
	}
	s, err := New(Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	resp := rpc(t, s, methodToolsCall, map[string]any{
		"name":      "list_skills",
		"arguments": map[string]any{"limit": 200},
	})
	text := resp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var body map[string]any
	if err := json.Unmarshal([]byte(text), &body); err != nil {
		t.Fatalf("content[0].text is not valid JSON: %v", err)
	}
	if body["truncated"] != true || body["total"] != float64(120) {
		t.Fatalf("expected truncated=true total=120, got %v", body)
	}
	if items := body["items"].([]any); len(items) >= 120 {
		t.Fatalf("items were not trimmed: %d", len(items))
	}
}

// P0-2：XIN_HOME 覆盖数据根（扁平便携布局），技能/提示词/写开关都从该目录读取。
func TestXINHomePortableDataRootAndWriteFlag(t *testing.T) {
	data := t.TempDir()
	mustWrite(t, filepath.Join(data, "config.json"), `{"mcpAllowWrite":true,"recommendUrl":"secret.example"}`)
	mustWrite(t, filepath.Join(data, "skills", "portable-skill", "SKILL.md"),
		"---\nname: portable-skill\ndescription: 便携技能\n---\n\n便携正文\n")
	mustWrite(t, filepath.Join(data, "prompts", "portable-note.md"),
		"---\nid: pnote\ntitle: 便携提示词\nversion: 1\n---\n\n便携提示词正文\n")
	t.Setenv("XIN_HOME", data)

	s, err := New(Options{Home: filepath.Join(t.TempDir(), "should-be-ignored")})
	if err != nil {
		t.Fatal(err)
	}
	if !s.paths.Portable || s.paths.ConfigFile != filepath.Join(data, "config.json") {
		t.Fatalf("paths = %+v", s.paths)
	}
	tools := rpc(t, s, methodToolsList, nil)["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 9 {
		t.Fatalf("portable write flag not read: tools = %d, want 9", len(tools))
	}
	raw := mustMarshal(t, rpc(t, s, methodToolsList, nil))
	if strings.Contains(raw, "secret.example") {
		t.Fatal("config.json leaked through MCP")
	}
	resp := rpc(t, s, methodToolsCall, map[string]any{
		"name":      "get_skill",
		"arguments": map[string]any{"slug": "portable-skill"},
	})
	text := resp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var body map[string]any
	if err := json.Unmarshal([]byte(text), &body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body["content"].(string), "便携正文") {
		t.Fatalf("read wrong skills root: %v", body["content"])
	}
	resp = rpc(t, s, methodToolsCall, map[string]any{
		"name":      "list_prompts",
		"arguments": map[string]any{},
	})
	text = resp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, "便携提示词") {
		t.Fatalf("read wrong prompts root: %s", text)
	}
}

// P0-2：readMcpAllowWrite 同样优先 XIN_HOME，区分便携与家目录布局。
func TestReadMcpAllowWriteXINHomeLayouts(t *testing.T) {
	portable := t.TempDir()
	mustWrite(t, filepath.Join(portable, "config.json"), `{"mcpAllowWrite":true}`)
	t.Setenv("XIN_HOME", portable)
	if !readMcpAllowWrite(t.TempDir()) {
		t.Fatal("portable XIN_HOME config.json was ignored")
	}
	mustWrite(t, filepath.Join(portable, "config.json"), `{"mcpAllowWrite":false}`)
	if readMcpAllowWrite(t.TempDir()) {
		t.Fatal("portable XIN_HOME config.json false was ignored")
	}

	atHome := t.TempDir()
	mustWrite(t, filepath.Join(atHome, ".xin-skill-vault", "config.json"), `{"mcpAllowWrite":true}`)
	t.Setenv("XIN_HOME", atHome)
	if !readMcpAllowWrite("") {
		t.Fatal("non-portable XIN_HOME config.json was ignored")
	}
}
