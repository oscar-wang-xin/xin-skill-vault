// Package promptlab 是提示词体检与确定性改写的纯规则引擎。
//
// 三条前提：
//   - 只用标准库，不联网、不调模型，同一份输入永远得到同一份输出；
//   - 代码块（``` / ~~~ 围栏）里的内容不参与任何规则匹配，也不会被自动修；
//   - 所有插入的占位文案都带「【待补充：…】」，绝不代写正文。
package promptlab

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// span 是原文里的 UTF-8 字节区间 [start, end)。
type span struct{ start, end int }

// invalidSpan 表示「这条问题指向不了具体位置」。
var invalidSpan = span{start: -1, end: -1}

// doc 是规则引擎读原文时的中间态。
//
// mask / flat 都是对 raw 的等长替换，所以任何在掩码上找到的偏移
// 都能直接拿回原文切片段；ribs 只在需要时用。
type doc struct {
	raw  string
	mask string // 代码块内的字节换成空格，换行保留
	flat string // 代码块内的字节（连换行）换成 'x'，避免跨行匹配落进代码块
	code []span

	stats Stats
	vars  []string

	// cjk 是中文字符数，用来判断插入占位文案该用中文还是英文。
	cjk int
}

// textLine 是一行的位置与内容（不含换行）。
type textLine struct {
	start, end int
	text       string
}

var (
	varRe      = regexp.MustCompile(`\{\{[^{}\n]{1,60}\}\}`)
	angleVarRe = regexp.MustCompile(`<[a-z][a-z0-9_]{0,30}>`)

	headingLineRe = regexp.MustCompile(`(?m)^ {0,3}#{1,6}[ \t]+\S`)
	listLineRe    = regexp.MustCompile(`(?m)^[ \t]*(?:[-*+]|\d{1,2}[.)])[ \t]+\S`)

	// 引擎自己插入的占位文案一律长这样：检查时按空格抹掉，
	// 免得「【待补充：…例如：…】」里的词反过来满足规则。
	placeholderRe = regexp.MustCompile(`【待补充[:：][^】\n]*】`)
)

// newDoc 把原文切成「原文 + 掩码 + 统计 + 占位符」。
func newDoc(raw string) doc {
	code := codeSpans(raw)
	mask, flat := maskCode(raw, code)
	mask = blankPlaceholders(mask)
	d := doc{raw: raw, mask: mask, flat: flat, code: code}
	d.stats = computeStats(raw, mask)
	d.vars = collectVars(mask)
	// 按原文算：mask 会把【待补充：…】抹成空格，先用 mask 算的话，
	// 插过一块中文占位之后 cjk 占比会被拉低，下一轮就会误判成英文。
	d.cjk = countCJK(raw)
	return d
}

// blankPlaceholders 把引擎自己插入的【待补充：…】按等长空格抹平，
// 这样它里面的「例如 / 字段 / 30 字」不会被当成作者写下的内容。
func blankPlaceholders(mask string) string {
	if !strings.Contains(mask, "【待补充") {
		return mask
	}
	return placeholderRe.ReplaceAllStringFunc(mask, func(m string) string {
		return strings.Repeat(" ", len(m))
	})
}

// codeSpans 找出所有围栏代码块的字节区间（含围栏行本身）。
// 没闭合的围栏一路算到文末——宁可少报，也不要在半截 JSON 里误报。
func codeSpans(raw string) []span {
	lines := splitTextLines(raw)
	out := []span{}
	for i := 0; i < len(lines); i++ {
		char, width, _, ok := fenceInfo(lines[i].text)
		if !ok {
			continue
		}
		end := len(raw)
		next := len(lines)
		for j := i + 1; j < len(lines); j++ {
			c2, w2, rest2, ok2 := fenceInfo(lines[j].text)
			if ok2 && c2 == char && w2 >= width && rest2 == "" {
				end = lines[j].end
				if end < len(raw) && raw[end] == '\r' {
					end++
				}
				if end < len(raw) && raw[end] == '\n' {
					end++
				}
				next = j + 1
				break
			}
		}
		out = append(out, span{start: lines[i].start, end: end})
		i = next - 1
	}
	return out
}

// fenceInfo 判断一行是不是围栏行，返回围栏字符、长度和围栏后面的信息串。
func fenceInfo(line string) (byte, int, string, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if len(trimmed) < 3 {
		return 0, 0, "", false
	}
	char := trimmed[0]
	if char != '`' && char != '~' {
		return 0, 0, "", false
	}
	width := 0
	for width < len(trimmed) && trimmed[width] == char {
		width++
	}
	if width < 3 {
		return 0, 0, "", false
	}
	return char, width, strings.TrimSpace(trimmed[width:]), true
}

// splitTextLines 按 \n 切行，保留每行的字节位置。
func splitTextLines(raw string) []textLine {
	out := []textLine{}
	start := 0
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\n' {
			end := i
			if end > start && raw[end-1] == '\r' {
				end--
			}
			out = append(out, textLine{start: start, end: end, text: raw[start:end]})
			start = i + 1
		}
	}
	if start < len(raw) {
		out = append(out, textLine{start: start, end: len(raw), text: raw[start:]})
	}
	return out
}

// maskCode 生成两份等长掩码：mask 保留换行，flat 连换行一起抹掉。
func maskCode(raw string, code []span) (string, string) {
	if len(code) == 0 {
		return raw, raw
	}
	mask := []byte(raw)
	flat := []byte(raw)
	for _, s := range code {
		start, end := s.start, s.end
		if start < 0 {
			start = 0
		}
		if end > len(raw) {
			end = len(raw)
		}
		for i := start; i < end; i++ {
			if mask[i] != '\n' && mask[i] != '\r' {
				mask[i] = ' '
			}
			flat[i] = 'x'
		}
	}
	return string(mask), string(flat)
}

// computeStats 只做粗估：数字用来给用户一个量级感，不追求精确。
func computeStats(raw, mask string) Stats {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Stats{}
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	lines := strings.Count(normalized, "\n") + 1
	if strings.HasSuffix(normalized, "\n") {
		lines--
	}
	return Stats{
		Chars:      utf8.RuneCountInString(raw),
		Lines:      lines,
		Paragraphs: countParagraphs(mask),
		EstTokens:  estimateTokens(raw),
		HasHeading: headingLineRe.MatchString(mask),
		HasList:    listLineRe.MatchString(mask),
	}
}

// countParagraphs 数非空段落（连续非空行算一段）。
func countParagraphs(text string) int {
	count := 0
	inBlock := false
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			inBlock = false
			continue
		}
		if !inBlock {
			count++
			inBlock = true
		}
	}
	return count
}

// estimateTokens 按「中文 1 字 ≈ 0.65 token、英文 4 字符 ≈ 1 token」粗估。
func estimateTokens(text string) int {
	cjk := 0
	other := 0
	for _, r := range text {
		if isCJK(r) {
			cjk++
		} else if r != '\n' && r != '\r' && r != '\t' && r != ' ' {
			other++
		}
	}
	if cjk == 0 && other == 0 {
		return 0
	}
	total := float64(cjk)*0.65 + float64(other)/4
	rounded := int(total + 0.5)
	if rounded == 0 {
		rounded = 1
	}
	return rounded
}

// collectVars 收集 {{占位符}} 与 <小写标签>，按出现顺序去重。
func collectVars(mask string) []string {
	type hit struct {
		at   int
		text string
	}
	hits := []hit{}
	for _, loc := range varRe.FindAllStringIndex(mask, -1) {
		hits = append(hits, hit{at: loc[0], text: mask[loc[0]:loc[1]]})
	}
	for _, loc := range angleVarRe.FindAllStringIndex(mask, -1) {
		hits = append(hits, hit{at: loc[0], text: mask[loc[0]:loc[1]]})
	}
	// 出现顺序稳定，方便前端直接照着渲染。
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].at < hits[j-1].at; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, h := range hits {
		if seen[h.text] {
			continue
		}
		seen[h.text] = true
		out = append(out, h.text)
	}
	return out
}

func countCJK(text string) int {
	n := 0
	for _, r := range text {
		if isCJK(r) {
			n++
		}
	}
	return n
}

// isCJK 判断是不是中日韩表意文字（够用的粗判据）。
func isCJK(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0x3040 && r <= 0x30FF) ||
		(r >= 0xAC00 && r <= 0xD7AF)
}

// inCode 判断某个字节偏移是否落在代码块里。
func (d *doc) inCode(offset int) bool {
	for _, s := range d.code {
		if offset >= s.start && offset < s.end {
			return true
		}
	}
	return false
}

// overlapsCode 判断区间是否和代码块有交集。
func (d *doc) overlapsCode(s span) bool {
	for _, c := range d.code {
		if s.start < c.end && c.start < s.end {
			return true
		}
	}
	return false
}

// pref 取掩码的前 n 个字符（按 rune 数，不按字节）。
func (d *doc) pref(n int) string {
	count := 0
	for i := range d.mask {
		if count == n {
			return d.mask[:i]
		}
		count++
	}
	return d.mask
}

// quote 截出一段给人看的原文片段：单行、最多 maxQuote 个字符。
const maxQuote = 28

func quoteOf(raw string, s span) string {
	if s.start < 0 || s.end < 0 || s.start >= len(raw) || s.end > len(raw) || s.end <= s.start {
		return ""
	}
	snippet := raw[s.start:s.end]
	snippet = strings.ReplaceAll(snippet, "\r\n", " ")
	snippet = strings.ReplaceAll(snippet, "\n", " ")
	snippet = strings.ReplaceAll(snippet, "\r", " ")
	snippet = strings.ReplaceAll(snippet, "\t", " ")
	snippet = strings.TrimSpace(snippet)
	runes := []rune(snippet)
	if len(runes) > maxQuote {
		return string(runes[:maxQuote]) + "…"
	}
	return snippet
}

// isBlank 判断是否只有空白。
func isBlank(text string) bool {
	return strings.TrimSpace(text) == ""
}

// lineStartOf 返回 offset 所在行的起始偏移。
func lineStartOf(raw string, offset int) int {
	for offset > 0 && raw[offset-1] != '\n' {
		offset--
	}
	return offset
}

// lineEndOf 返回 offset 所在行的结束偏移（含换行）。
func lineEndOf(raw string, offset int) int {
	for offset < len(raw) && raw[offset] != '\n' {
		offset++
	}
	if offset < len(raw) {
		offset++
	}
	return offset
}
