package promptlab

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 模糊词：说了等于没说，落地时必然返工。
var fuzzyWordsZH = []string{
	"大约", "大概", "尽量", "尽可能", "适当", "适量", "一些", "稍微", "略微", "有点",
	"差不多", "若干", "等等", "之类", "详细一点", "简洁一点", "不要太长", "越多越好",
	"多一点", "少一点", "好好", "更佳", "最好", "比较好",
}

var fuzzyWordsEN = regexp.MustCompile(`(?i)\b(approximately|roughly|around|maybe|perhaps|as appropriate|if possible|try to|a few|more or less|whenever possible|kind of|sort of|relatively|etc)\b`)

// 空强调词：不携带信息，删掉不影响格式。
// 只收「一定是修饰语」的词；非常 / 特别 / 十分 / 绝对 / 千万 这类
// 会嵌进别的词里（非常规、特别行政区、绝对值、千万级），删了会改原意，不收。
var emphasisWordsZH = []string{
	"请务必", "务必", "一定要", "非常重要", "十分关键", "极其重要",
	"仔细", "认真", "彻底",
}

var emphasisWordsEN = regexp.MustCompile(`(?i)\b(really|definitely|absolutely|very important|carefully|thoroughly|be sure to|make sure to|strictly)\b`)

// 客套：删掉更省上下文。
// 「麻烦」单独两个字不收——「这个流程很麻烦」里的麻烦是实词，删了就坏了。
var courtesyWordsZH = []string{
	"你好", "您好", "请帮我", "麻烦你", "麻烦您", "谢谢你", "谢谢", "辛苦你了",
	"辛苦了", "不好意思", "拜托",
}

var courtesyWordsEN = regexp.MustCompile(`(?i)\b(hello|hi there|please help me|thanks a lot|thanks|thank you|sorry to bother you)\b`)

var (
	openingPronounZH = regexp.MustCompile(`^\s*(?:[-*+>]\s*|["“'「『(（]){0,3}(它|他|她|这个|那个|这些|那些|上述|上面|前述|其)`)
	openingPronounEN = regexp.MustCompile(`(?i)^\s*(?:[-*+>]\s*|["'(]){0,3}(this|that|it|they|these|those|such|the above)\b`)
)

type wordHit struct {
	word string
	at   span
}

// ruleP01 模糊词，同一词只报一次。
func checkP01(d doc) []Finding {
	out := []Finding{}
	for _, h := range scanWordHits(d.mask, fuzzyWordsZH, fuzzyWordsEN) {
		out = append(out, d.finding(ruleP01, sevWarn, h.at, nil))
	}
	return out
}

// ruleP02 空强调词，可删。
func checkP02(d doc) []Finding {
	out := []Finding{}
	for _, h := range scanWordHits(d.mask, emphasisWordsZH, emphasisWordsEN) {
		out = append(out, d.finding(ruleP02, sevInfo, h.at, deleteFix(trimDeleteSpan(d.raw, h.at))))
	}
	return out
}

// ruleP03 客套话，可删。
func checkP03(d doc) []Finding {
	out := []Finding{}
	for _, h := range scanWordHits(d.mask, courtesyWordsZH, courtesyWordsEN) {
		out = append(out, d.finding(ruleP03, sevInfo, h.at, deleteFix(trimDeleteSpan(d.raw, h.at))))
	}
	return out
}

// trimDeleteSpan 把紧跟在被删词后面的标点一起带走，免得删完留下
// 「，写个文案…」或「…不要太长。！」这种残句。只吞一个句读符号，
// 不动后面的文字；词在文首时顺带吞掉它后面的空格。
func trimDeleteSpan(raw string, s span) span {
	if s.end < len(raw) {
		if r, size := utf8.DecodeRuneInString(raw[s.end:]); strings.ContainsRune("，。！？；：、,.!?;:）)】」”", r) {
			s.end += size
		}
	}
	if s.start == 0 {
		for s.end < len(raw) {
			r, size := utf8.DecodeRuneInString(raw[s.end:])
			if r != ' ' && r != '\t' {
				break
			}
			s.end += size
		}
	}
	return s
}

// ruleP04 重复句：归一化相似度 ≥ 0.82 的两句，删后出现的那句。
func checkP04(d doc) []Finding {
	sentences := d.sentences()
	out := []Finding{}
	for i := range sentences {
		if utf8len(sentences[i].norm) < 8 {
			continue
		}
		for j := 0; j < i; j++ {
			if utf8len(sentences[j].norm) < 8 {
				continue
			}
			if dice(sentences[i].norm, sentences[j].norm) >= 0.82 {
				out = append(out, d.finding(ruleP04, sevInfo, sentences[i].at, deleteSentenceFix(d.raw, sentences[i].at)))
				break
			}
		}
	}
	return out
}

// ruleP05 开头就指代不清（第一句主语是「它 / 这个 / this」之类）。
func checkP05(d doc) []Finding {
	sentences := d.sentences()
	for i := 0; i < len(sentences) && i < 2; i++ {
		text := d.mask[sentences[i].at.start:sentences[i].at.end]
		if loc := openingPronounZH.FindStringSubmatchIndex(text); loc != nil {
			at := span{sentences[i].at.start + loc[2], sentences[i].at.start + loc[3]}
			return []Finding{d.finding(ruleP05, sevInfo, at, nil)}
		}
		if loc := openingPronounEN.FindStringSubmatchIndex(text); loc != nil {
			at := span{sentences[i].at.start + loc[2], sentences[i].at.start + loc[3]}
			return []Finding{d.finding(ruleP05, sevInfo, at, nil)}
		}
	}
	return nil
}

// scanWordHits 在掩码里找出所有词表命中：按位置排序、同一位置长的优先、
// 同一词只留第一次、重叠的后面那个丢掉。
func scanWordHits(mask string, zh []string, en *regexp.Regexp) []wordHit {
	hits := []wordHit{}
	for _, w := range zh {
		if loc := strings.Index(mask, w); loc >= 0 {
			hits = append(hits, wordHit{word: w, at: span{loc, loc + len(w)}})
		}
	}
	if en != nil {
		for _, loc := range en.FindAllStringIndex(mask, -1) {
			hits = append(hits, wordHit{word: strings.ToLower(mask[loc[0]:loc[1]]), at: span{loc[0], loc[1]}})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].at.start != hits[j].at.start {
			return hits[i].at.start < hits[j].at.start
		}
		return hits[i].at.end > hits[j].at.end
	})
	out := []wordHit{}
	seen := map[string]bool{}
	for _, h := range hits {
		if seen[h.word] {
			continue
		}
		overlap := false
		for _, k := range out {
			if h.at.start < k.at.end && k.at.start < h.at.end {
				overlap = true
				break
			}
		}
		if overlap {
			continue
		}
		seen[h.word] = true
		out = append(out, h)
	}
	return out
}

type sentence struct {
	at   span
	norm string
}

// sentences 按中英文句末标点和换行切句；只有归一化后够长的句子才算候选。
func (d *doc) sentences() []sentence {
	out := []sentence{}
	mask := d.mask
	start := 0
	for i := 0; i < len(mask); i++ {
		size, ok := sentenceEnd(mask, i)
		if !ok {
			continue
		}
		end := i + size
		if s := d.makeSentence(start, end); s != nil {
			out = append(out, *s)
		}
		start = end
		i = end - 1
	}
	if start < len(mask) {
		if s := d.makeSentence(start, len(mask)); s != nil {
			out = append(out, *s)
		}
	}
	return out
}

// sentenceEnd 判断第 i 个字节是不是句子结尾，同时返回该字符占几个字节。
func sentenceEnd(mask string, i int) (int, bool) {
	r, size := utf8.DecodeRuneInString(mask[i:])
	switch r {
	case '。', '！', '？', '!', '?', '\n':
		return size, true
	case '.':
		// 英文句子：点号后面得是空白或结尾，避免把 2.5 / example.com 切断。
		next := i + size
		if next >= len(mask) || mask[next] == ' ' || mask[next] == '\n' || mask[next] == '\t' {
			return size, true
		}
	}
	return size, false
}

// makeSentence 切出 [start, end) 里的句子，去掉首尾空白。
func (d *doc) makeSentence(start, end int) *sentence {
	for start < end && (d.mask[start] == ' ' || d.mask[start] == '\t' || d.mask[start] == '\r' || d.mask[start] == '\n') {
		start++
	}
	for end > start && (d.mask[end-1] == ' ' || d.mask[end-1] == '\t' || d.mask[end-1] == '\r' || d.mask[end-1] == '\n') {
		end--
	}
	if end <= start {
		return nil
	}
	norm := normalizeSentence(d.mask[start:end])
	if norm == "" {
		return nil
	}
	return &sentence{at: span{start, end}, norm: norm}
}

// normalizeSentence 只留字母、数字和汉字，用来比相似度。
func normalizeSentence(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// dice 是字符二元组的 Dice 相似度：0（完全不像）到 1（完全一样）。
func dice(a, b string) float64 {
	if a == b {
		return 1
	}
	ra, rb := []rune(a), []rune(b)
	if len(ra) < 2 || len(rb) < 2 {
		return 0
	}
	gramsA := map[string]int{}
	for i := 0; i+1 < len(ra); i++ {
		gramsA[string(ra[i:i+2])]++
	}
	gramsB := map[string]int{}
	for i := 0; i+1 < len(rb); i++ {
		gramsB[string(rb[i:i+2])]++
	}
	common := 0
	for gram, count := range gramsA {
		if other, ok := gramsB[gram]; ok {
			if count < other {
				common += count
			} else {
				common += other
			}
		}
	}
	return 2 * float64(common) / float64(len(ra)-1+len(rb)-1)
}

// deleteSentenceFix 删掉一句：整行只有这句时连行一起删，避免留下空行。
func deleteSentenceFix(raw string, s span) *Fix {
	lineStart := lineStartOf(raw, s.start)
	lineEnd := lineEndOf(raw, s.end)
	if strings.TrimSpace(raw[lineStart:s.start]) == "" && strings.TrimSpace(raw[s.end:lineEnd]) == "" {
		return deleteFix(span{lineStart, lineEnd})
	}
	return deleteFix(s)
}
