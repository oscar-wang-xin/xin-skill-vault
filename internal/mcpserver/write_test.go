package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/promptmd"
)

func TestWriteToolsHiddenByDefault(t *testing.T) {
	s, _ := newTestServer(t)
	resp := rpc(t, s, methodToolsList, nil)
	tools := resp["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 7 {
		t.Fatalf("tools = %d, want 7 read-only", len(tools))
	}
	// 关着的时候调用的报错必须是 E_WRITE_DISABLED，而不是 E_UNKNOWN_TOOL。
	data := call(t, s, "save_prompt", map[string]any{"title": "a", "body": "b"}, true)
	if !strings.Contains(data["error"].(string), "E_WRITE_DISABLED") {
		t.Fatalf("error = %v", data["error"])
	}
}

func TestWriteToolsFromConfigAllowFlag(t *testing.T) {
	s, home := newTestServer(t)
	cfgDir := filepath.Join(home, ".xin-skill-vault")
	mustDir(t, cfgDir)
	mustWrite(t, filepath.Join(cfgDir, "config.json"), `{"mcpAllowWrite":true,"recommendUrl":"secret.example"}`)

	resp := rpc(t, s, methodToolsList, nil)
	tools := resp["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 9 {
		t.Fatalf("tools = %d, want 9 with write tools", len(tools))
	}
	// 配置文件里的其它字段绝不能出现在任何工具输出里。
	raw := mustMarshal(t, resp)
	if strings.Contains(raw, "secret.example") {
		t.Fatal("config.json leaked through MCP")
	}
}

func mustMarshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newWriteEnabledServer(t *testing.T) (*Server, string) {
	t.Helper()
	s, home := newTestServer(t)
	yes := true
	s.opts.AllowWrite = &yes
	return s, home
}

func TestSavePromptIdempotentAndConflict(t *testing.T) {
	s, _ := newWriteEnabledServer(t)
	args := map[string]any{"title": "新提示词", "body": "正文内容", "category": "写作", "tags": []any{"测试"}}
	first := call(t, s, "save_prompt", args, false)
	id := first["id"].(string)
	if first["skipped"] != false || id == "" {
		t.Fatalf("first save = %v", first)
	}
	// 再存一次一模一样：幂等，返回同一个 ID。
	second := call(t, s, "save_prompt", args, false)
	if second["skipped"] != true || second["id"] != id {
		t.Fatalf("duplicate save = %v", second)
	}
	// 同标题同分类、正文不同：默认拒绝。
	changed := map[string]any{"title": "新提示词", "body": "另一份正文", "category": "写作"}
	conflict := call(t, s, "save_prompt", changed, false)
	if conflict["conflict"] != true {
		t.Fatalf("expected conflict, got %v", conflict)
	}
	// force=true 另建一条。
	changed["force"] = true
	forced := call(t, s, "save_prompt", changed, false)
	if forced["id"] == id || forced["skipped"] != false {
		t.Fatalf("forced save = %v", forced)
	}
	// 主程序列表里能读到两条。
	listed := call(t, s, "list_prompts", map[string]any{"category": "写作"}, false)
	if listed["total"].(float64) != 3 { // 原有 p1 + 两条新增
		t.Fatalf("list total = %v", listed["total"])
	}
}

func TestSavePromptRejectsInvalidInput(t *testing.T) {
	s, _ := newWriteEnabledServer(t)
	for _, args := range []map[string]any{
		{"title": "", "body": "x"},
		{"title": "x", "body": ""},
		{"title": "x", "body": "y", "category": "../escape"},
		{"title": "x", "body": "y", "tags": []any{"a/b"}},
		{"title": "x", "body": "y", "force": "true"},
	} {
		data := call(t, s, "save_prompt", args, true)
		if !strings.Contains(data["error"].(string), "E_INVALID_ARG") {
			t.Fatalf("args %v got %v", args, data["error"])
		}
	}
}

func TestUpdatePromptMetaTagsAndCategory(t *testing.T) {
	s, home := newWriteEnabledServer(t)
	// 只加/删指定标签，不整表覆盖；分类不变。
	res := call(t, s, "update_prompt_meta", map[string]any{
		"id": "p1", "addTags": []any{"新标签"}, "removeTags": []any{"办公"},
	}, false)
	tags := res["tags"].([]any)
	if len(tags) != 2 || tags[0] != "周报" || tags[1] != "新标签" {
		t.Fatalf("tags = %v", tags)
	}
	// 分类变更：文件从 写作/ 移到 办公/，正文与置顶保持。
	res = call(t, s, "update_prompt_meta", map[string]any{
		"id": "p1", "category": "办公",
	}, false)
	if res["category"] != "办公" {
		t.Fatalf("category = %v", res["category"])
	}
	oldPath := filepath.Join(home, ".xin", "prompts", "写作", "p1-v2.md")
	newPath := filepath.Join(home, ".xin", "prompts", "办公", "p1-v2.md")
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("old file still exists after category change")
	}
	parsed, err := promptmd.Parse(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if !parsed.Pinned || parsed.Version != 2 || !strings.Contains(parsed.Body, "第二版置顶正文") {
		t.Fatalf("moved file lost metadata: %+v", parsed)
	}
}

func TestUpdatePromptMetaRejectsBadID(t *testing.T) {
	s, _ := newWriteEnabledServer(t)
	for _, id := range []string{"../", `..\`, "C:\\Windows", "not-exist"} {
		data := call(t, s, "update_prompt_meta", map[string]any{"id": id}, true)
		if !strings.Contains(data["error"].(string), "E_INVALID_ARG") && !strings.Contains(data["error"].(string), "E_NOT_FOUND") {
			t.Fatalf("id %q got %v", id, data["error"])
		}
	}
}
