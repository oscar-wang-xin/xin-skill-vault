package vault

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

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

// suggestionSearchCache 复用同一份语料的 BM25 索引。
//
// 提示词优化页每敲一次字都会请求一次「可借鉴」；语料（技巧清单 + 提示词库）
// 没变时不应重新分词。key 由调用方用版本号 / 文件 stat 拼出来（不哈希全部正文）。
type suggestionSearchCache struct {
	mu        sync.Mutex
	signature string
	searcher  *promptlab.Searcher
}

var suggestionCache suggestionSearchCache

func cachedSuggestionSearcher(key string, docs []promptlab.SuggestionDoc) *promptlab.Searcher {
	suggestionCache.mu.Lock()
	defer suggestionCache.mu.Unlock()
	if suggestionCache.searcher != nil && suggestionCache.signature == key {
		return suggestionCache.searcher
	}
	suggestionCache.searcher = promptlab.NewSearcher(docs)
	suggestionCache.signature = key
	return suggestionCache.searcher
}

// SuggestPromptTips 从技巧清单缓存 + 我的提示词库里找至多 3 条可借鉴的。
//
// 两路语料都只读本地：
//   - 技巧清单读 prompt-tips.json 缓存（不存在 / 坏了就跳过这一路，**不发起网络请求**）；
//   - 我的提示词库按库版本号缓存整份列表（出错也只跳过这一路，不把页面的体检结果一起弄丢）。
//
// 这个接口是「边输入边体检」的，每敲一次字都会调一次，所以两路语料都不重读磁盘：
// 技巧清单按 mtime 缓存解析结果，提示词库按 Service 的版本号缓存（任何写操作
// 或一次成功的磁盘同步都会 +1）。检索本身是纯函数，且 BM25 索引按语料签名复用。
// 永远返回非 nil 切片：前端的 v-if 直接判 length，不用再处理 null。
func (s *Service) SuggestPromptTips(text string, excludePromptID string) []ipc.PromptLabSuggestionDTO {
	// 先取身份、再取语料：中途即使有人写了库 / 换了缓存文件，最多只是「多算一次」，
	// 绝不会拿旧语料占住新 key（反过来先取语料后取号，就会把旧索引钉在新 key 上）。
	gen := s.promptLibGen.Load()
	tipsDocs, tipsKey := s.cachedPromptTipDocs()
	docs := []promptlab.SuggestionDoc{}
	docs = append(docs, tipsDocs...)

	// 语料 2：用户自己的提示词库（空正文的跳过）。
	// 正在体检的那条不在这里剔除——剔除会让语料随 excludePromptID 变化、索引没法复用；
	// 改成搜索命中后过滤（多取一条正好补位）。
	for _, doc := range s.cachedPromptLibraryDocs() {
		if strings.TrimSpace(doc.Body) == "" {
			continue
		}
		docs = append(docs, doc)
	}

	key := fmt.Sprintf("%p|%d|%s", s, gen, tipsKey)
	excluded := "prompt:" + excludePromptID
	out := make([]ipc.PromptLabSuggestionDTO, 0, promptLabSuggestLimit)
	for _, hit := range cachedSuggestionSearcher(key, docs).Search(text, promptLabSuggestLimit+1) {
		if hit.ID == excluded {
			continue
		}
		if len(out) >= promptLabSuggestLimit {
			break
		}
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

// promptLibraryCorpus 缓存「我的提示词库」这一路语料。
//
// 键是 Service 上的版本号而不是内容签名：签名要把全部正文哈希一遍，
// 而版本号只是一次 Load，写操作与磁盘同步各自 +1，够用且几乎零成本。
// 缓存同时记住是哪个 Service（版本号各自从 0 起算，不记会把别的库的语料当成自己的）。
type promptLibraryCorpus struct {
	mu      sync.Mutex
	svc     *Service
	version uint64
	loaded  bool
	docs    []promptlab.SuggestionDoc
}

var promptLibraryCache promptLibraryCorpus

// cachedPromptLibraryDocs 返回提示词库语料；没变时直接复用上次结果。
//
// 失效靠 bumpPromptLibrary 把 loaded 置 false（任何写入 / 一次 ListPrompts 同步都会 bump）。
// 另外这里取语料前记 gen、构建后再核一次：ListPrompts 自己 bump 一次，所以正常落定是 gen+1；
// 若期间还有别的写入/同步（gen 更多），这份可能已经旧了——这次照常返回（它本来就是刚读到的），
// 但先不缓存，下次重取。这样旧语料永远不会被记成新版本。
func (s *Service) cachedPromptLibraryDocs() []promptlab.SuggestionDoc {
	promptLibraryCache.mu.Lock()
	if promptLibraryCache.loaded && promptLibraryCache.svc == s {
		docs := promptLibraryCache.docs
		promptLibraryCache.mu.Unlock()
		return docs
	}
	promptLibraryCache.mu.Unlock()

	gen := s.promptLibGen.Load()
	list, err := s.ListPrompts()
	if err != nil {
		// 库读不出来只跳过这一路，不要把页面的体检结果一起弄丢。
		return nil
	}
	docs := make([]promptlab.SuggestionDoc, 0, len(list))
	for _, p := range list {
		docs = append(docs, promptlab.SuggestionDoc{
			ID:       "prompt:" + p.ID,
			Source:   "library",
			Title:    p.Title,
			Summary:  promptBodySummary(p.Body),
			Body:     p.Body,
			Category: p.Category,
		})
	}
	promptLibraryCache.mu.Lock()
	if s.promptLibGen.Load() == gen+1 {
		promptLibraryCache.svc = s
		promptLibraryCache.docs = docs
		promptLibraryCache.loaded = true
	}
	promptLibraryCache.mu.Unlock()
	return docs
}

// promptTipsDocCache 缓存技巧清单这一路语料，按缓存文件的 mtime + 大小失效。
type promptTipsDocCache struct {
	mu      sync.Mutex
	path    string
	modTime time.Time
	size    int64
	loaded  bool
	docs    []promptlab.SuggestionDoc
}

var promptTipsDocs promptTipsDocCache

// cachedPromptTipDocs 返回技巧清单语料与这份语料的身份（路径+大小+mtime）。
// 身份和语料来自同一次 stat，调用方拿它当缓存 key 就不会错配。只读缓存文件，绝不发起网络请求。
func (s *Service) cachedPromptTipDocs() ([]promptlab.SuggestionDoc, string) {
	path := s.promptTipsCachePath()
	info, err := os.Stat(path)
	if err != nil {
		return nil, ""
	}
	key := path + "|" + strconv.FormatInt(info.Size(), 10) + "|" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
	promptTipsDocs.mu.Lock()
	if promptTipsDocs.loaded && promptTipsDocs.path == path &&
		promptTipsDocs.size == info.Size() && promptTipsDocs.modTime.Equal(info.ModTime()) {
		docs := promptTipsDocs.docs
		promptTipsDocs.mu.Unlock()
		return docs, key
	}
	promptTipsDocs.mu.Unlock()

	cached, ok := loadPromptTipsCache(path)
	if !ok {
		return nil, key
	}
	docs := make([]promptlab.SuggestionDoc, 0, len(cached.Feed.Tips))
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
	promptTipsDocs.mu.Lock()
	promptTipsDocs.path = path
	promptTipsDocs.size = info.Size()
	promptTipsDocs.modTime = info.ModTime()
	promptTipsDocs.docs = docs
	promptTipsDocs.loaded = true
	promptTipsDocs.mu.Unlock()
	return docs, key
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
