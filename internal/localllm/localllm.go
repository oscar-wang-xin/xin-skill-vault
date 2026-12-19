// Package localllm 探测并调用本机的小模型运行时（Ollama / llama.cpp / LM Studio）。
//
// 三条硬约束写在这里，别处不再重复：
//   - 只连 127.0.0.1：任何非回环地址在发请求之前就被拒掉，提示词不会离开本机；
//   - 只用标准库：不引第三方 HTTP / SDK 依赖；
//   - 探测快、对话慢：探测是进页面时做的（每个 300ms 超时），对话的超时由调用方的
//     ctx 决定（30 秒 / 15 秒），这里不自带 client 级超时。
package localllm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// probeTimeout 是单个运行时的探测超时：探测失败就当没装，不能拖慢进页面。
	probeTimeout = 300 * time.Millisecond
	// maxBodyBytes 是单次响应体上限：本机接口的响应都很小，超了说明对面不是我们要的东西。
	maxBodyBytes = 1 << 20
	// errBodyRunes 是非 2xx 时回显 body 的字数上限（只为了让人看懂哪里错了）。
	errBodyRunes = 200
)

// 采样参数与上下文长度固定（设计稿 §5.2）：小模型按诊断单改一句话，不需要更多自由度。
const (
	chatTemperature = 0.2
	chatTopP        = 0.9
	chatNumCtx      = 4096
	chatMaxTokens   = 512
)

// 运行时 ID（前端按这个值挑 provider）。
const (
	IDOllama   = "ollama"
	IDLlamaCpp = "llama.cpp"
	IDLMStudio = "lmstudio"
)

// Provider 是探测到的一个本机运行时。
type Provider struct {
	ID      string // "ollama" | "llama.cpp" | "lmstudio"
	Name    string // "Ollama" / "llama.cpp" / "LM Studio"
	BaseURL string
	Models  []string
}

// runtime 是一个探测目标。openAI 为 true 表示走 OpenAI 兼容接口。
type runtime struct {
	id     string
	name   string
	base   string
	openAI bool
}

// runtimes 的顺序就是 Detect 的返回顺序：ollama → llama.cpp → lmstudio。
// 三个都是本机地址，写死不给配——配成远程地址就等于把提示词发出去。
var runtimes = []runtime{
	{id: IDOllama, name: "Ollama", base: "http://127.0.0.1:11434"},
	{id: IDLlamaCpp, name: "llama.cpp", base: "http://127.0.0.1:8080", openAI: true},
	{id: IDLMStudio, name: "LM Studio", base: "http://127.0.0.1:1234", openAI: true},
}

// client 不带超时：每次调用都走 ctx，探测 300ms、对话 30 秒由调用方定。
var client = &http.Client{}

// Detect 并行探测三个本机地址；返回有模型列表的运行时（顺序固定为
// ollama → llama.cpp → lmstudio）。永远返回非 nil 切片。
func Detect(ctx context.Context) []Provider {
	return detect(ctx, runtimes)
}

// detect 是 Detect 的实现。目标列表做成参数只是为了测试能指向 httptest
// 起的假端点；线上永远用 runtimes（三个写死的 127.0.0.1 地址）。
func detect(ctx context.Context, specs []runtime) []Provider {
	if ctx == nil {
		ctx = context.Background()
	}
	found := make([]Provider, len(specs))
	ok := make([]bool, len(specs))

	var wg sync.WaitGroup
	for i := range specs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rt := specs[i]
			models, err := probe(ctx, rt)
			if err != nil || len(models) == 0 {
				return
			}
			found[i] = Provider{ID: rt.id, Name: rt.name, BaseURL: rt.base, Models: models}
			ok[i] = true
		}(i)
	}
	wg.Wait()

	out := make([]Provider, 0, len(specs))
	for i := range specs {
		if ok[i] {
			out = append(out, found[i])
		}
	}
	return out
}

// probe 探一个运行时，拿到它的模型列表。
func probe(ctx context.Context, rt runtime) ([]string, error) {
	pctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	endpoint := rt.base + "/api/tags"
	if rt.openAI {
		endpoint = rt.base + "/v1/models"
	}
	body, err := request(pctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if rt.openAI {
		return parseOpenAIModels(body)
	}
	return parseOllamaModels(body)
}

// parseOllamaModels 解析 Ollama 的 /api/tags：{"models":[{"name":"qwen3:1.7b"}]}。
func parseOllamaModels(body []byte) ([]string, error) {
	var payload struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析 Ollama 模型列表失败: %w", err)
	}
	out := []string{}
	for _, m := range payload.Models {
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = strings.TrimSpace(m.Model)
		}
		out = appendModel(out, name)
	}
	return out, nil
}

// parseOpenAIModels 解析 OpenAI 兼容的 /v1/models：{"data":[{"id":"..."}]}。
func parseOpenAIModels(body []byte) ([]string, error) {
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析模型列表失败: %w", err)
	}
	out := []string{}
	for _, m := range payload.Data {
		out = appendModel(out, strings.TrimSpace(m.ID))
	}
	return out, nil
}

// appendModel 收一个模型名：空的跳过、embedding 模型跳过、重复的只留一个。
func appendModel(out []string, name string) []string {
	if name == "" || isEmbeddingModel(name) {
		return out
	}
	for _, seen := range out {
		if seen == name {
			return out
		}
	}
	return append(out, name)
}

// isEmbeddingModel 认掉 embedding 模型：它们不能对话，列出来只会让人选错。
func isEmbeddingModel(name string) bool {
	lower := strings.ToLower(name)
	return strings.Contains(lower, "embed") || strings.Contains(lower, "bge")
}

// Chat 调一次非流式对话，返回回复正文（不 trim，由调用方决定怎么收拾）。
//
// provider.ID 为 ollama 时走 /api/chat，其余走 OpenAI 兼容的 /v1/chat/completions。
func Chat(ctx context.Context, provider Provider, model, system, user string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return "", errors.New("没有指定模型")
	}
	base := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if base == "" {
		return "", errors.New("本地模型地址为空")
	}
	if provider.ID == IDOllama {
		return chatOllama(ctx, base, model, system, user)
	}
	return chatOpenAI(ctx, base, model, system, user)
}

// chatMessage 是一种角色的一句话。
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// polishMessages 是 system + user 两条消息（Ollama 与 OpenAI 都用这个形状）。
func polishMessages(system, user string) []chatMessage {
	return []chatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}
}

// chatOllama 走 Ollama 的 /api/chat（非流式）。
func chatOllama(ctx context.Context, base, model, system, user string) (string, error) {
	payload := struct {
		Model    string        `json:"model"`
		Messages []chatMessage `json:"messages"`
		Stream   bool          `json:"stream"`
		Options  struct {
			Temperature float64 `json:"temperature"`
			TopP        float64 `json:"top_p"`
			NumCtx      int     `json:"num_ctx"`
			NumPredict  int     `json:"num_predict"`
		} `json:"options"`
	}{
		Model:    model,
		Messages: polishMessages(system, user),
		Stream:   false,
	}
	payload.Options.Temperature = chatTemperature
	payload.Options.TopP = chatTopP
	payload.Options.NumCtx = chatNumCtx
	payload.Options.NumPredict = chatMaxTokens

	body, err := request(ctx, http.MethodPost, base+"/api/chat", payload)
	if err != nil {
		return "", err
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("解析 Ollama 回复失败: %w", err)
	}
	return out.Message.Content, nil
}

// chatOpenAI 走 OpenAI 兼容的 /v1/chat/completions（非流式）。
func chatOpenAI(ctx context.Context, base, model, system, user string) (string, error) {
	payload := struct {
		Model       string        `json:"model"`
		Messages    []chatMessage `json:"messages"`
		Temperature float64       `json:"temperature"`
		TopP        float64       `json:"top_p"`
		MaxTokens   int           `json:"max_tokens"`
		Stream      bool          `json:"stream"`
	}{
		Model:       model,
		Messages:    polishMessages(system, user),
		Temperature: chatTemperature,
		TopP:        chatTopP,
		MaxTokens:   chatMaxTokens,
		Stream:      false,
	}

	body, err := request(ctx, http.MethodPost, base+"/v1/chat/completions", payload)
	if err != nil {
		return "", err
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("解析模型回复失败: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", errors.New("模型没有返回任何内容")
	}
	return out.Choices[0].Message.Content, nil
}

// request 发一次本机请求并读出 body（最多 1MB）。
// 非 2xx 与连接失败都返回带上下文的 error；payload 为 nil 时不带 body。
func request(ctx context.Context, method, endpoint string, payload any) ([]byte, error) {
	if err := ensureLoopback(endpoint); err != nil {
		return nil, err
	}

	var reader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("构造请求失败: %w", err)
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBodyBytes))
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("%s 返回 HTTP %d：%s", endpoint, resp.StatusCode, shortBody(body))
	}
	return body, nil
}

// ensureLoopback 把住「只连 127.0.0.1」这条线。
func ensureLoopback(endpoint string) error {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("地址不合法: %w", err)
	}
	if parsed.Scheme != "http" {
		return fmt.Errorf("只支持 http 本机地址: %s", endpoint)
	}
	if parsed.Hostname() != "127.0.0.1" {
		return fmt.Errorf("只允许访问本机 127.0.0.1: %s", endpoint)
	}
	return nil
}

// shortBody 把错误响应压缩成一行短文本：换行抹平，超长截断。
func shortBody(body []byte) string {
	text := strings.Join(strings.Fields(string(body)), " ")
	if text == "" {
		return "（空响应）"
	}
	runes := []rune(text)
	if len(runes) > errBodyRunes {
		return string(runes[:errBodyRunes]) + "…"
	}
	return text
}
