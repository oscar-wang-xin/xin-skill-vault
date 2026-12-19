package localllm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ollamaServer 假扮一个 Ollama：/api/tags 给模型列表，/api/chat 回一句话。
func ollamaServer(t *testing.T, models []string, reply string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tags", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" || r.Method != http.MethodGet {
			t.Errorf("探测请求不对: %s %s", r.Method, r.URL.Path)
		}
		list := make([]map[string]string, 0, len(models))
		for _, m := range models {
			list = append(list, map[string]string{"name": m})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"models": list})
	})
	mux.HandleFunc("/api/chat", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]string{"role": "assistant", "content": reply},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// openAIServer 假扮 llama.cpp / LM Studio（OpenAI 兼容）。
func openAIServer(t *testing.T, models []string, reply string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		list := make([]map[string]string, 0, len(models))
		for _, m := range models {
			list = append(list, map[string]string{"id": m})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": reply}},
			},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// 探测解析 + 顺序 + embedding 过滤。
func TestDetectParsesModelsInFixedOrder(t *testing.T) {
	ollama := ollamaServer(t, []string{
		"qwen3:1.7b",
		"nomic-embed-text:latest",
		"bge-m3:latest",
		"EMBEDDINGGEMMA:300m",
		"qwen3:1.7b", // 重复的只留一个
	}, "ok")
	llama := openAIServer(t, []string{"qwen3-1.7b-q4_k_m.gguf", "text-embedding-bge.gguf"}, "ok")

	got := detect(context.Background(), []runtime{
		{id: IDOllama, name: "Ollama", base: ollama.URL},
		{id: IDLlamaCpp, name: "llama.cpp", base: llama.URL, openAI: true},
		{id: IDLMStudio, name: "LM Studio", base: "http://127.0.0.1:1", openAI: true},
	})

	if len(got) != 2 {
		t.Fatalf("应该只有两个 provider，实得 %d 个: %+v", len(got), got)
	}
	if got[0].ID != IDOllama || got[1].ID != IDLlamaCpp {
		t.Errorf("顺序应为 ollama → llama.cpp，实得 %s → %s", got[0].ID, got[1].ID)
	}
	if got[0].Name != "Ollama" || got[0].BaseURL != ollama.URL {
		t.Errorf("provider 字段不对: %+v", got[0])
	}
	if len(got[0].Models) != 1 || got[0].Models[0] != "qwen3:1.7b" {
		t.Errorf("embedding 应该被过滤掉: %v", got[0].Models)
	}
	if len(got[1].Models) != 1 || got[1].Models[0] != "qwen3-1.7b-q4_k_m.gguf" {
		t.Errorf("OpenAI 兼容端点也应过滤 embedding: %v", got[1].Models)
	}
}

// 空模型列表 = 没装：不算可用 provider。
func TestDetectSkipsEmptyModelList(t *testing.T) {
	ollama := ollamaServer(t, []string{}, "")
	openai := openAIServer(t, []string{"nomic-embed-text"}, "")

	got := detect(context.Background(), []runtime{
		{id: IDOllama, name: "Ollama", base: ollama.URL},
		{id: IDLMStudio, name: "LM Studio", base: openai.URL, openAI: true},
	})
	if len(got) != 0 {
		t.Fatalf("没有可用模型就不该返回 provider: %+v", got)
	}
}

// 非 2xx / 解析失败都只当「没探到」，不报错也不阻塞其它 provider。
func TestDetectToleratesBrokenEndpoints(t *testing.T) {
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(broken.Close)
	garbage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not json at all"))
	}))
	t.Cleanup(garbage.Close)
	good := ollamaServer(t, []string{"qwen3:1.7b"}, "ok")

	got := detect(context.Background(), []runtime{
		{id: IDOllama, name: "Ollama", base: broken.URL},
		{id: IDLlamaCpp, name: "llama.cpp", base: garbage.URL, openAI: true},
		{id: IDLMStudio, name: "LM Studio", base: good.URL},
	})
	if len(got) != 1 || got[0].ID != IDLMStudio {
		t.Fatalf("只应返回探到的那个 provider: %+v", got)
	}
}

// 探测有 300ms 上限：对面挂着不回也只是「没探到」。
func TestDetectProbeTimesOut(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(3 * time.Second):
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(slow.Close)

	start := time.Now()
	got := detect(context.Background(), []runtime{{id: IDOllama, name: "Ollama", base: slow.URL}})
	if len(got) != 0 {
		t.Fatalf("超时的端点不该算探到: %+v", got)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("探测应该 300ms 就放弃，实耗 %v", elapsed)
	}
}

// Ollama 对话：请求体形状要对，取 message.content。
func TestChatOllama(t *testing.T) {
	var seen map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" || r.Method != http.MethodPost {
			t.Errorf("对话请求不对: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&seen); err != nil {
			t.Errorf("请求体不是 JSON: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]string{"role": "assistant", "content": "  改好了的一句。 "},
		})
	}))
	t.Cleanup(srv.Close)

	got, err := Chat(context.Background(), Provider{ID: IDOllama, Name: "Ollama", BaseURL: srv.URL},
		"qwen3:1.7b", "你是校对员", "改这一句")
	if err != nil {
		t.Fatalf("Chat 失败: %v", err)
	}
	if got != "  改好了的一句。 " {
		t.Errorf("应原样返回 message.content，实得 %q", got)
	}

	if seen["model"] != "qwen3:1.7b" || seen["stream"] != false {
		t.Errorf("model / stream 不对: %v", seen)
	}
	msgs, _ := seen["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("应有 system + user 两条消息，实得 %d 条", len(msgs))
	}
	first, _ := msgs[0].(map[string]any)
	second, _ := msgs[1].(map[string]any)
	if first["role"] != "system" || first["content"] != "你是校对员" {
		t.Errorf("system 消息不对: %v", first)
	}
	if second["role"] != "user" || second["content"] != "改这一句" {
		t.Errorf("user 消息不对: %v", second)
	}
	options, _ := seen["options"].(map[string]any)
	if options["temperature"] != 0.2 || options["top_p"] != 0.9 ||
		options["num_ctx"] != float64(4096) || options["num_predict"] != float64(512) {
		t.Errorf("采样参数应为 temperature 0.2 / top_p 0.9 / num_ctx 4096 / num_predict 512: %v", options)
	}
}

// OpenAI 兼容对话：请求体形状要对，取 choices[0].message.content。
func TestChatOpenAICompatible(t *testing.T) {
	var seen map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != http.MethodPost {
			t.Errorf("对话请求不对: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&seen); err != nil {
			t.Errorf("请求体不是 JSON: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": "改好了。"}},
			},
		})
	}))
	t.Cleanup(srv.Close)

	got, err := Chat(context.Background(), Provider{ID: IDLMStudio, Name: "LM Studio", BaseURL: srv.URL},
		"qwen3-1.7b", "你是校对员", "改这一句")
	if err != nil {
		t.Fatalf("Chat 失败: %v", err)
	}
	if got != "改好了。" {
		t.Errorf("应返回 choices[0].message.content，实得 %q", got)
	}
	if seen["model"] != "qwen3-1.7b" || seen["stream"] != false ||
		seen["temperature"] != 0.2 || seen["top_p"] != 0.9 || seen["max_tokens"] != float64(512) {
		t.Errorf("请求体不对: %v", seen)
	}
}

// 非 2xx 要报错，并把状态码与一小段 body 带出来。
func TestChatReturnsStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "model 'nope' not found", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	_, err := Chat(context.Background(), Provider{ID: IDOllama, BaseURL: srv.URL}, "nope", "s", "u")
	if err == nil {
		t.Fatal("非 2xx 应报错")
	}
	msg := err.Error()
	if !strings.Contains(msg, "404") || !strings.Contains(msg, "model 'nope' not found") {
		t.Errorf("错误里应带状态码与短 body，实得: %s", msg)
	}
}

// body 不是 JSON 也要报错，不能当成空回复糊过去。
func TestChatRejectsUnparsableBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>not json</html>"))
	}))
	t.Cleanup(srv.Close)

	if _, err := Chat(context.Background(), Provider{ID: IDOllama, BaseURL: srv.URL}, "qwen3:1.7b", "s", "u"); err == nil {
		t.Fatal("解析失败应报错")
	}
	// OpenAI 兼容侧同理。
	if _, err := Chat(context.Background(), Provider{ID: IDLlamaCpp, BaseURL: srv.URL}, "qwen3", "s", "u"); err == nil {
		t.Fatal("解析失败应报错")
	}
}

// ctx 到期就放弃，不等着对面回话。
func TestChatHonoursContextTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(release)
		srv.Close()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := Chat(ctx, Provider{ID: IDOllama, BaseURL: srv.URL}, "qwen3:1.7b", "s", "u"); err == nil {
		t.Fatal("超时应报错")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("ctx 超时应立刻返回，实耗 %v", elapsed)
	}
}

// 只许连 127.0.0.1：远程地址在发请求之前就被拒掉（提示词不出本机）。
func TestChatRefusesRemoteHost(t *testing.T) {
	for _, base := range []string{"http://example.com:11434", "http://192.168.1.10:11434", "https://127.0.0.1:11434"} {
		if _, err := Chat(context.Background(), Provider{ID: IDOllama, BaseURL: base}, "m", "s", "u"); err == nil {
			t.Errorf("%s 应该被拒", base)
		}
	}
}

// 空模型 / 空地址是配置问题，不要真的发请求。
func TestChatNeedsModelAndBase(t *testing.T) {
	if _, err := Chat(context.Background(), Provider{ID: IDOllama, BaseURL: "http://127.0.0.1:1"}, "  ", "s", "u"); err == nil {
		t.Error("没给模型应报错")
	}
	if _, err := Chat(context.Background(), Provider{ID: IDOllama}, "qwen3:1.7b", "s", "u"); err == nil {
		t.Error("没给地址应报错")
	}
}

// OpenAI 兼容端点了 200 但一条 choices 都没有，也要报错。
func TestChatEmptyChoices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{}})
	}))
	t.Cleanup(srv.Close)

	if _, err := Chat(context.Background(), Provider{ID: IDLlamaCpp, BaseURL: srv.URL}, "qwen3", "s", "u"); err == nil {
		t.Fatal("没有 choices 应报错")
	}
}
