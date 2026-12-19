package vault

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
	"sync"

	"xinskillvault/internal/ipc"
	"xinskillvault/internal/promptlab"
)

// 提示词优化（Prompt Lab）的入口。
//
// 这一层只做转接：规则引擎是纯函数，不碰磁盘、不碰网络、不改任何存储——
// 「不偷偷写回」这条边界就落在这里。保存由前端显式调用 createPrompt /
// updatePrompt 走现有的版本体系。

// ReviewPrompt 体检一段提示词，返回分数、六维、findings 与潜在分数。
func (s *Service) ReviewPrompt(text string) ipc.PromptLabReviewDTO {
	return promptlab.Review(text)
}

// ApplyPromptFix 采纳某一条 finding：在当前文本上重新体检，找到该 rule 的
// 第 occurrence 条并应用它的安全改写；没有可改的内容时原样返回。
func (s *Service) ApplyPromptFix(text string, rule string, occurrence int) ipc.PromptLabRewriteDTO {
	return promptlab.ApplyFix(text, rule, occurrence)
}

// ApplyAllPromptFixes 应用全部安全自动修（不改写作者原话）。
func (s *Service) ApplyAllPromptFixes(text string) ipc.PromptLabRewriteDTO {
	return promptlab.ApplyAllFixes(text)
}

// ApplyPromptTemplate 把没有分节的提示词按模板重排（只搬原句，不改写、不增内容）。
func (s *Service) ApplyPromptTemplate(text string) ipc.PromptLabRewriteDTO {
	return promptlab.ApplyTemplate(text)
}

// ListPromptScores 给提示词库里的每条提示词打一次分，供列表页显示徽章。
//
// 列表每次刷新都会重算，所以按正文 sha1 缓存：正文没改的条目直接取上次结果。
// ListPrompts 失败就原样报错——分数是附带的，不能因为算分把提示词列表也弄丢。
func (s *Service) ListPromptScores() ([]ipc.PromptScoreDTO, error) {
	list, err := s.ListPrompts()
	if err != nil {
		return nil, err
	}
	out := make([]ipc.PromptScoreDTO, 0, len(list))
	for _, p := range list {
		score := promptScoreOf(p.Body)
		out = append(out, ipc.PromptScoreDTO{ID: p.ID, Score: score.score, Level: score.level})
	}
	return out, nil
}

// promptScore 是一段正文的体检结论（只留列表页要用的两个值）。
type promptScore struct {
	score int
	level string
}

// 「可借鉴」最多给 3 条，摘要最多 60 字（设计稿 §4）。
const (
	promptLabSuggestLimit = 3
	promptLabSummaryLimit = 60
)

// SuggestPromptTips 从技巧清单缓存 + 我的提示词库里找至多 3 条可借鉴的。
//
// 两路语料都只读本地：
//   - 技巧清单读 prompt-tips.json 缓存（不存在 / 坏了就跳过这一路，**不发起网络请求**）；
//   - 我的提示词库走 ListPrompts（出错也只跳过这一路，不把页面的体检结果一起弄丢）。
//
// 检索本身是纯函数（promptlab.Suggest），这里只负责拼语料与转 DTO。
// 永远返回非 nil 切片：前端的 v-if 直接判 length，不用再处理 null。
func (s *Service) SuggestPromptTips(text string, excludePromptID string) []ipc.PromptLabSuggestionDTO {
	docs := []promptlab.SuggestionDoc{}

	// 语料 1：技巧清单的本地缓存。只读缓存——这里绝不去拉网络，
	// 「连不上清单也不报错，只是这块不显示」（§4）就落在这一个 if 上。
	if cached, ok := loadPromptTipsCache(s.promptTipsCachePath()); ok {
		for _, tip := range cached.Feed.Tips {
			docs = append(docs, promptlab.SuggestionDoc{
				ID:       "tip:" + tip.ID,
				Source:   "tip",
				Title:    tip.Title,
				Summary:  tip.Summary,
				Body:     tip.Content,
				Category: tip.Category,
			})
		}
	}

	// 语料 2：用户自己的提示词库。正在体检的那条自己不算「可借鉴」。
	if list, err := s.ListPrompts(); err == nil {
		for _, p := range list {
			if p.ID == excludePromptID || strings.TrimSpace(p.Body) == "" {
				continue
			}
			docs = append(docs, promptlab.SuggestionDoc{
				ID:       "prompt:" + p.ID,
				Source:   "library",
				Title:    p.Title,
				Summary:  promptBodySummary(p.Body),
				Body:     p.Body,
				Category: p.Category,
			})
		}
	}

	out := make([]ipc.PromptLabSuggestionDTO, 0, promptLabSuggestLimit)
	for _, hit := range promptlab.Suggest(text, docs, promptLabSuggestLimit) {
		out = append(out, ipc.PromptLabSuggestionDTO{
			ID:       hit.ID,
			Source:   hit.Source,
			Title:    hit.Title,
			Summary:  hit.Summary,
			Body:     hit.Body,
			Category: hit.Category,
			Topic:    hit.Topic,
			Score:    hit.Score,
		})
	}
	return out
}

// promptBodySummary 取正文第一行当摘要：去换行、最多 60 字（按字符算，不切坏汉字）。
// 提示词库里没有单独的摘要字段，列表页和检索都用这一份。
func promptBodySummary(body string) string {
	line := ""
	for _, raw := range strings.Split(body, "\n") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			line = trimmed
			break
		}
	}
	runes := []rune(strings.Join(strings.Fields(line), " "))
	if len(runes) > promptLabSummaryLimit {
		return string(runes[:promptLabSummaryLimit]) + "…"
	}
	return string(runes)
}

// promptScoreCache 按正文 sha1 缓存分数。
//
// 用包级缓存而不是 Service 上的字段：体检是纯函数，结论只与正文有关，
// 和「哪个 Service 实例」没关系。缓存有固定上限，超出后按插入顺序淘汰最旧条目。
const promptScoreCacheLimit = 512

type promptScoreStore struct {
	mu    sync.Mutex
	items map[string]promptScore
	order []string
}

var promptScoreCache = &promptScoreStore{items: map[string]promptScore{}}

func (c *promptScoreStore) load(key string) (promptScore, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	score, ok := c.items[key]
	return score, ok
}

func (c *promptScoreStore) store(key string, score promptScore) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.items[key]; !exists {
		c.order = append(c.order, key)
		for len(c.order) > promptScoreCacheLimit {
			oldest := c.order[0]
			c.order = c.order[1:]
			delete(c.items, oldest)
		}
	}
	c.items[key] = score
}

// promptScoreOf 算一段正文的分数，同一段正文只体检一次。
func promptScoreOf(body string) promptScore {
	sum := sha1.Sum([]byte(body))
	key := hex.EncodeToString(sum[:])
	if score, ok := promptScoreCache.load(key); ok {
		return score
	}
	reviewed := promptlab.Review(body)
	score := promptScore{score: reviewed.Score, level: reviewed.Level}
	promptScoreCache.store(key, score)
	return score
}
