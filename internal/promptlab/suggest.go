package promptlab

import (
	"math"
	"sort"
	"strings"
)

// L1 语料检索：体检出 findings 之后，按「主题」去两份本地语料里捞可借鉴的条目。
//
// 三条前提，与包里的规则引擎一致：
//   - 纯本地、纯函数：不发网络请求、不读磁盘、不调模型，同一份输入永远同样的结果；
//   - 不引分词库：几百条中文语料用「字符二元组 + BM25」已经够用，毫秒出结果；
//   - 只给参考：返回的条目带原文，改不改、抄不抄由作者决定。

// SuggestionDoc 是语料里的一条候选：技巧清单的一条，或用户提示词库的一条。
type SuggestionDoc struct {
	ID       string
	Source   string // "tip" | "library"
	Title    string
	Summary  string
	Body     string
	Category string
}

// Suggestion 是检索结果：候选本身 + 命中主题 + BM25 分数。
type Suggestion struct {
	ID       string
	Source   string
	Title    string
	Summary  string
	Body     string
	Category string
	Topic    string // 命中主题的 key
	Score    float64
}

// topicSpec 把「规则 → 主题 → 查询词」这张表收在一处（设计稿 §4）。
//
// H01–H03 是卫生问题（零宽字符、引号、空行），没有可借鉴的内容，不进这张表。
type topicSpec struct {
	key   string
	rules []string
	query string
}

var suggestionTopics = []topicSpec{
	{"task", []string{ruleT01}, "任务 目标 要求 明确 具体 做什么"},
	{"structure", []string{ruleT02}, "结构 分节 步骤 标题 小节"},
	{"output", []string{ruleT03, ruleT04}, "输出格式 返回 JSON 字段 格式 示例"},
	{"role", []string{ruleT05}, "角色 身份 专家 你是 设定"},
	{"fallback", []string{ruleC01}, "信息不足 不确定 不要编造 说明"},
	{"constraint", []string{ruleC02, ruleC03, ruleC04}, "约束 要求 限制 不要 必须 禁止 规则"},
	{"precision", []string{ruleP01, ruleP05}, "具体 明确 量化 数字 长度 标准"},
	{"concision", []string{ruleP02, ruleP03, ruleP04}, "精简 简洁 冗余 重复 删除"},
	{"input", []string{ruleE01, ruleE03}, "输入 变量 占位符 数据 材料"},
	{"example", []string{ruleE02}, "示例 例子 样例 输入 输出"},
	{"variable", []string{ruleE04}, "变量 占位符 模板 参数"},
}

// topicByRule 是「规则 id → 主题」的反查表；不在表里的规则（H01–H03）不参与检索。
var topicByRule = func() map[string]topicSpec {
	out := map[string]topicSpec{}
	for _, spec := range suggestionTopics {
		for _, rule := range spec.rules {
			out[rule] = spec
		}
	}
	return out
}()

// BM25 的两个参数取文献常用值：k1 控制词频饱和，b 控制长度归一化的力度。
const (
	bm25K1 = 1.2
	bm25B  = 0.75
)

// Suggest 按当前文本的体检结果，从语料里挑出最相关的至多 limit 条。
//
// Searcher 把一份语料的 BM25 索引缓存下来，供多次查询复用。
//
// 「边输入边体检」会反复检索同一份提示词库；索引只与语料有关，
// 语料没变就不该每次重新分词。
type Searcher struct {
	idx  bm25Index
	docs []SuggestionDoc
}

// NewSearcher 为一份语料建好索引；之后可以并发地多次 Search（索引只读）。
func NewSearcher(docs []SuggestionDoc) *Searcher {
	return &Searcher{idx: newBM25Index(docs), docs: docs}
}

// Search 与 Suggest 的结果完全一致，只是复用已建好的索引。
func (s *Searcher) Search(text string, limit int) []Suggestion {
	if s == nil || limit <= 0 || len(s.docs) == 0 || isBlank(text) {
		return []Suggestion{}
	}
	topics := suggestionTopicsFor(reviewCore(text).Findings)
	if len(topics) == 0 {
		return []Suggestion{}
	}

	index := s.idx
	docs := s.docs
	type acc struct {
		score float64 // 所有主题的贡献之和
		best  float64 // 单主题最大贡献
		topic string
	}
	accs := make([]acc, len(docs))
	for _, spec := range topics {
		for i, score := range index.score(termFreq(tokenize(spec.query))) {
			if score <= 0 {
				continue
			}
			accs[i].score += score
			if score > accs[i].best {
				accs[i].best = score
				accs[i].topic = spec.key
			}
		}
	}

	out := make([]Suggestion, 0, limit)
	for i, a := range accs {
		if a.score <= 0 {
			continue
		}
		d := docs[i]
		out = append(out, Suggestion{
			ID:       d.ID,
			Source:   d.Source,
			Title:    d.Title,
			Summary:  d.Summary,
			Body:     d.Body,
			Category: d.Category,
			Topic:    a.topic,
			Score:    a.score,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Suggest 是「一份语料只查一次」的便捷入口。
//
// 做法：先用 reviewCore 拿 findings，把每条 finding 的规则翻成主题，
// 再用主题的查询词对语料跑 BM25。同一主题下每个文档的正分**相加**聚合
// （对多个主题都沾边的条目确实更该推），Topic 记「单主题得分最高」的那一个；
// 没有正分的不返回。按分数降序、同分按 ID 升序，截断到 limit。
//
// 空文本 / 空语料 / limit <= 0 / 体检干净，都安全返回空切片（不是 nil）。
func Suggest(text string, docs []SuggestionDoc, limit int) []Suggestion {
	return NewSearcher(docs).Search(text, limit)
}

// suggestionTopicsFor 把 findings 翻成去重后的主题列表。
//
// findings 已按 error → warn → info 排好，所以先命中错误级规则对应的主题。
func suggestionTopicsFor(findings []Finding) []topicSpec {
	out := []topicSpec{}
	seen := map[string]bool{}
	for _, f := range findings {
		spec, ok := topicByRule[f.Rule]
		if !ok || seen[spec.key] {
			continue
		}
		seen[spec.key] = true
		out = append(out, spec)
	}
	return out
}

// ---------- BM25 ----------

// bm25Doc 是一篇文档的词频与长度。
type bm25Doc struct {
	tf map[string]int
	dl int
}

// bm25Index 是语料的倒排统计（这里只用 df 与各文档词频，语料规模小，不需要倒排链）。
type bm25Index struct {
	docs  []bm25Doc
	df    map[string]int
	avgdl float64
}

func newBM25Index(docs []SuggestionDoc) bm25Index {
	idx := bm25Index{docs: make([]bm25Doc, 0, len(docs)), df: map[string]int{}}
	total := 0
	for _, d := range docs {
		tokens := tokenize(searchText(d))
		tf := map[string]int{}
		for _, tok := range tokens {
			tf[tok]++
		}
		for term := range tf {
			idx.df[term]++
		}
		idx.docs = append(idx.docs, bm25Doc{tf: tf, dl: len(tokens)})
		total += len(tokens)
	}
	if len(docs) > 0 {
		idx.avgdl = float64(total) / float64(len(docs))
	}
	return idx
}

// searchText 是参与检索的文档文本：标题重复一次作加权，其余字段各算一份。
// 字段之间用换行隔开，免得「前一个字段的末尾汉字 + 后一个字段的开头汉字」拼出假二元组。
func searchText(d SuggestionDoc) string {
	return strings.Join([]string{d.Title, d.Title, d.Category, d.Summary, d.Body}, "\n")
}

// score 给每篇文档算一次查询的 BM25 分；语料里没有的词直接跳过（df = 0）。
// 查询词的遍历顺序固定（先排序），保证同一份输入的浮点求和顺序一致。
func (idx bm25Index) score(query map[string]int) []float64 {
	out := make([]float64, len(idx.docs))
	if idx.avgdl <= 0 || len(query) == 0 {
		return out
	}
	terms := make([]string, 0, len(query))
	for term := range query {
		terms = append(terms, term)
	}
	sort.Strings(terms)

	n := float64(len(idx.docs))
	for _, term := range terms {
		df := idx.df[term]
		if df == 0 {
			continue
		}
		idf := math.Log(1 + (n-float64(df)+0.5)/(float64(df)+0.5))
		for i, d := range idx.docs {
			tf := d.tf[term]
			if tf == 0 {
				continue
			}
			denom := float64(tf) + bm25K1*(1-bm25B+bm25B*float64(d.dl)/idx.avgdl)
			out[i] += float64(query[term]) * idf * (float64(tf) * (bm25K1 + 1)) / denom
		}
	}
	return out
}

// ---------- 分词 ----------

// tokenize 把文本切成检索词：
//
//   - 连续的 Han 字按字符二元组滑窗（「输出格式」→ 输出 / 出格 / 格式），单字保留；
//   - 拉丁字母与数字按连续串取小写词（「JSON 字段」→ json / 字段）；
//   - 其余字符（标点、空白、换行）只是分隔符。
//
// 不引分词库：语料是几十 KB 的短文案，二元组召回够用，也没有词典要维护。
func tokenize(s string) []string {
	out := []string{}
	var han []rune
	var word []rune

	flushHan := func() {
		if len(han) == 1 {
			out = append(out, string(han))
		}
		for i := 0; i+1 < len(han); i++ {
			out = append(out, string(han[i:i+2]))
		}
		han = han[:0]
	}
	flushWord := func() {
		if len(word) > 0 {
			out = append(out, strings.ToLower(string(word)))
		}
		word = word[:0]
	}

	for _, r := range s {
		switch {
		case isHan(r):
			flushWord()
			han = append(han, r)
		case isWordRune(r):
			flushHan()
			word = append(word, r)
		default:
			flushHan()
			flushWord()
		}
	}
	flushHan()
	flushWord()
	return out
}

// termFreq 把词序列数成词频表（查询侧用；重复出现的词按次数加权）。
func termFreq(tokens []string) map[string]int {
	out := make(map[string]int, len(tokens))
	for _, tok := range tokens {
		out[tok]++
	}
	return out
}

// isHan 判断是不是 Han 字（CJK 统一表意文字各区块）。
func isHan(r rune) bool {
	switch {
	case r >= 0x4E00 && r <= 0x9FFF, // 基本区
		r >= 0x3400 && r <= 0x4DBF,   // 扩展 A
		r >= 0xF900 && r <= 0xFAFF,   // 兼容表意文字
		r >= 0x20000 && r <= 0x2A6DF: // 扩展 B
		return true
	}
	return false
}

// isWordRune 判断是不是拉丁字母或数字（查询词表里出现的数据类词靠它成词）。
func isWordRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}
