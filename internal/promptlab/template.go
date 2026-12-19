package promptlab

import (
	"regexp"
	"strings"
)

// 模板重排：给没有分节的提示词套上标准结构（设计稿 §7 · M2）。
//
// 两条硬边界，与 E01 / T03 的自动修一致：
//   - 只搬原句、加小节标题和列表符，不改写、不删词、不增正文；
//   - 缺「输入」或「输出格式」时只放带【待补充：…】的占位小节，绝不代写内容。
//
// 已经有 `#` 标题的提示词原样返回：作者既然分了节，就不该被另一套结构覆盖。

// 单元的归类。
const (
	ukExample    = "example"
	ukRole       = "role"
	ukOutput     = "output"
	ukTask       = "task"
	ukConstraint = "constraint"
	ukInput      = "input"
	ukOther      = "other"
)

// 模板小节的标题（「输入」「输出格式」由 E01 / T03 的 helper 提供，不在重复一份）。
const (
	headTaskZH    = "## 任务"
	headTaskEN    = "## Task"
	headInputZH   = "## 输入"
	headInputEN   = "## Input"
	headRequireZH = "## 要求"
	headRequireEN = "## Requirements"
	headOutputZH  = "## 输出格式"
	headOutputEN  = "## Output format"
	headExampleZH = "## 示例"
	headExampleEN = "## Examples"
	headExtraZH   = "## 补充说明"
	headExtraEN   = "## Notes"
)

var (
	// constraintCueRe 是「要求 / 约束」的线索词（设计稿 §M2 的词表 + 等价的英文说法）。
	constraintCueRe = regexp.MustCompile(`(?i)(不要|必须|禁止|不能|不得|别|要求|注意|确保|避免|至少|不超过|最多|只用|仅|字数|每条|` +
		`\b(?:must|never|avoid|ensure|require|requires|required|at most|at least|no more than|only|limit)\b|do not|don't|don’t)`)

	// roleTailRe 命中「你是…，请/帮我/把/将/给我/麻烦 …」里的那个逗号与后面的请求词
	// （英文的 please 等价于「请」，否则英文角色句拆不开）。
	roleTailRe = regexp.MustCompile(`[，,][ \t]*(请|帮我|帮忙|把|将|给我|麻烦|[Pp]lease\b)`)
)

// templateUnit 是重排时搬动的最小单位：一句话、一个列表项或一整个代码块。
type templateUnit struct {
	text string
	kind string
}

// ApplyTemplate 把没有分节（没有 # 标题）的提示词按模板重排；已有标题结构就原样返回（Changed=false）。
func ApplyTemplate(text string) RewriteResult {
	result := RewriteResult{Text: text, Applied: []string{}, Review: Review(text)}
	if isBlank(text) {
		return result
	}
	d := newDoc(text)
	if d.stats.HasHeading {
		return result
	}
	next := assembleTemplate(d)
	if next == text {
		return result
	}
	result.Text = next
	result.Applied = []string{"TEMPLATE"}
	result.Changed = true
	result.Review = Review(next)
	return result
}

// assembleTemplate 按固定顺序把单元拼回一篇带小节的提示词。
func assembleTemplate(d doc) string {
	buckets := map[string][]string{}
	for _, u := range templateUnits(d) {
		buckets[u.kind] = append(buckets[u.kind], u.text)
	}
	// 任务为空时把第一条「补充」提上来当任务，免得留下一个空的小节。
	if len(buckets[ukTask]) == 0 && len(buckets[ukOther]) > 0 {
		buckets[ukTask] = buckets[ukOther][:1]
		buckets[ukOther] = buckets[ukOther][1:]
	}

	blocks := []string{}
	if role := buckets[ukRole]; len(role) > 0 {
		// 角色句不加标题，放在最前面。
		blocks = append(blocks, strings.Join(role, "\n"))
	}
	if task := buckets[ukTask]; len(task) > 0 {
		blocks = append(blocks, d.placeholder(headTaskZH, headTaskEN)+"\n"+strings.Join(task, "\n"))
	} else {
		// 连「补充」都没得提上来时，任务小节也要留一个占位：空着比藏起来诚实。
		blocks = append(blocks, d.placeholder(headTaskZH, headTaskEN)+"\n"+d.placeholder(
			"【待补充：用一句话说明要 AI 做什么。】",
			"[TODO: Say in one sentence what the AI should do.]",
		))
	}
	switch input := buckets[ukInput]; {
	case len(input) > 0:
		blocks = append(blocks, d.placeholder(headInputZH, headInputEN)+"\n"+strings.Join(input, "\n"))
	case len(d.vars) == 0:
		// 没有输入说明也没写 {{占位符}}：放一段占位（与 E01 同一份文案）。
		blocks = append(blocks, inputPlaceholderSection(d))
	}
	// 有 {{占位符}} 但没有输入单元时省略这一节：变量本身已经在别处说明进什么了。
	if req := buckets[ukConstraint]; len(req) > 0 {
		lines := make([]string, 0, len(req))
		for _, item := range req {
			lines = append(lines, requirementLine(item))
		}
		blocks = append(blocks, d.placeholder(headRequireZH, headRequireEN)+"\n"+strings.Join(lines, "\n"))
	}
	if out := buckets[ukOutput]; len(out) > 0 {
		blocks = append(blocks, d.placeholder(headOutputZH, headOutputEN)+"\n"+strings.Join(out, "\n"))
	} else {
		blocks = append(blocks, outputPlaceholderSection(d))
	}
	if example := buckets[ukExample]; len(example) > 0 {
		// 代码块原样保留；多个示例之间空一行。
		blocks = append(blocks, d.placeholder(headExampleZH, headExampleEN)+"\n"+strings.Join(example, "\n\n"))
	}
	if extra := buckets[ukOther]; len(extra) > 0 {
		blocks = append(blocks, d.placeholder(headExtraZH, headExtraEN)+"\n"+strings.Join(extra, "\n"))
	}
	if len(blocks) == 0 {
		return d.raw
	}
	return strings.Join(blocks, "\n\n") + "\n"
}

// requirementLine 让要求逐条成行：已有列表符号的原样保留，没有的前缀 "- "。
func requirementLine(text string) string {
	if listLineRe.MatchString(text) {
		return text
	}
	return "- " + text
}

// templateUnits 把正文切成单元：代码块整体算一个，其余按空行分段、段内断句，
// 列表项各自成单元（原标点一律保留）。
func templateUnits(d doc) []templateUnit {
	out := []templateUnit{}
	pos := 0
	for _, cs := range d.code {
		if cs.start > pos && cs.start <= len(d.raw) {
			out = append(out, chunkUnits(d.raw[pos:cs.start])...)
		}
		end := cs.end
		if end > len(d.raw) {
			end = len(d.raw)
		}
		block := strings.Trim(d.raw[cs.start:end], "\n")
		if strings.TrimSpace(block) != "" {
			out = append(out, templateUnit{text: block, kind: ukExample})
		}
		pos = end
	}
	if pos < len(d.raw) {
		out = append(out, chunkUnits(d.raw[pos:])...)
	}
	return out
}

// chunkUnits 切一段不含代码块的正文：空行分段、段内按 。！？!? 断句，列表项单独成单元。
func chunkUnits(chunk string) []templateUnit {
	lines := strings.Split(strings.ReplaceAll(chunk, "\r\n", "\n"), "\n")
	out := []templateUnit{}
	para := []string{}
	flush := func() {
		if len(para) == 0 {
			return
		}
		body := strings.Join(para, "\n")
		para = para[:0]
		for _, sentence := range splitSentences(body) {
			out = append(out, classifyUnit(sentence)...)
		}
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			continue
		}
		if listLineRe.MatchString(line) {
			flush()
			out = append(out, classifyUnit(trimmed)...)
			continue
		}
		para = append(para, trimmed)
	}
	flush()
	return out
}

// splitSentences 按 。！？!? 断句（保留原标点）；句末跟着的引号 / 括号留给上一句。
func splitSentences(text string) []string {
	out := []string{}
	runes := []rune(text)
	start := 0
	for i := 0; i < len(runes); i++ {
		if !isSentenceEnd(runes[i]) {
			continue
		}
		j := i + 1
		for j < len(runes) && (isSentenceEnd(runes[j]) || isSentenceWrap(runes[j])) {
			j++
		}
		if piece := strings.TrimSpace(string(runes[start:j])); piece != "" {
			out = append(out, piece)
		}
		start = j
		i = j - 1
	}
	if piece := strings.TrimSpace(string(runes[start:])); piece != "" {
		out = append(out, piece)
	}
	return out
}

func isSentenceEnd(r rune) bool {
	return r == '。' || r == '！' || r == '？' || r == '!' || r == '?'
}

// isSentenceWrap 是句末跟着走的收尾符号，拆开就会把一句话劈成两半。
func isSentenceWrap(r rune) bool {
	switch r {
	case '”', '’', '」', '』', '）', ')', '"', '\'', '】', '》':
		return true
	}
	return false
}

// classifyUnit 给一个单元归类；角色句能拆出「请求」时拆成角色 + 后半句两条。
func classifyUnit(text string) []templateUnit {
	kind := unitKind(text)
	if kind != ukRole {
		return []templateUnit{{text: text, kind: kind}}
	}
	head, tail, ok := splitRole(text)
	if !ok {
		return []templateUnit{{text: text, kind: ukRole}}
	}
	return append([]templateUnit{{text: head, kind: ukRole}}, classifyUnit(tail)...)
}

// unitKind 按设计稿 §M2 的优先级归类：示例 → 角色 → 输出 → 任务 → 要求 → 输入 → 补充。
func unitKind(text string) string {
	switch {
	case exampleCueRe.MatchString(text):
		return ukExample
	case roleRe.MatchString(text):
		return ukRole
	case outputTraceRe.MatchString(text) || jsonRe.MatchString(text):
		return ukOutput
	case hasTaskVerb(text):
		return ukTask
	case constraintCueRe.MatchString(text):
		return ukConstraint
	case inputCueRe.MatchString(text) || varRe.MatchString(text):
		// 带 {{占位符}} 的句子天然是在说「要输入什么」（任务句有动词，早一步归到任务了）。
		return ukInput
	default:
		return ukOther
	}
}

// splitRole 在「你是…，请/帮我/…」的逗号处拆开：前半是角色，后半继续归类。
// 找不到能接住请求的逗号就整句当角色（ok=false）。
func splitRole(text string) (head, tail string, ok bool) {
	loc := roleTailRe.FindStringSubmatchIndex(text)
	if loc == nil {
		return "", "", false
	}
	head = strings.TrimSpace(text[:loc[0]])
	tail = strings.TrimSpace(text[loc[2]:])
	if head == "" || tail == "" || tail == text {
		return "", "", false
	}
	return head, tail, true
}
