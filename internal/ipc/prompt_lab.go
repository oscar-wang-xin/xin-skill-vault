package ipc

import "xinskillvault/internal/promptlab"

// 提示词优化（Prompt Lab）的跨进程契约。
//
// 规则引擎只有一处实现（internal/promptlab），这里直接复用它的输出结构，
// 不再抄一份字段——抄一份就会有两处真相，前端调一次改一次。
// 用类型别名而不是新类型，是为了让 Wails 生成器把 JSON 结构与引擎一一对应。

// PromptLabReviewDTO 是一次体检的结果：分数、六维、findings、统计、占位符。
type PromptLabReviewDTO = promptlab.ReviewResult

// PromptLabRewriteDTO 是一次改写的结果：新文本 + 用过的规则 + 新文本的体检。
type PromptLabRewriteDTO = promptlab.RewriteResult

// PromptLabSuggestionDTO 是一条「可借鉴」（L1 语料检索的结果）。
//
// 字段与 promptlab.Suggestion 一一对应；这里写成新类型而不是别名，
// 是因为引擎那边不带 json tag（纯逻辑不关心传输格式）。
type PromptLabSuggestionDTO struct {
	ID       string  `json:"id"`
	Source   string  `json:"source"`
	Title    string  `json:"title"`
	Summary  string  `json:"summary"`
	Body     string  `json:"body"`
	Category string  `json:"category"`
	Topic    string  `json:"topic"`
	Score    float64 `json:"score"`
}

// PromptScoreDTO 是提示词列表上的一枚分数徽章：分数 + 等级（A/B/C/D）。
//
// 只有这三个字段：列表页不渲染 finding 明细，带回来只会让几十张卡片的响应变大。
type PromptScoreDTO struct {
	ID    string `json:"id"`
	Score int    `json:"score"`
	Level string `json:"level"`
}
