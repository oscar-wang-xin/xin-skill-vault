package promptlab

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	inputCueRe = regexp.MustCompile(`(?i)(输入|下面是|以下是|如下是|如下|给定|提供|素材|原文|内容如下|这段|这条|粘贴|附上|附的|input|below|given|provided|context|following|source text|the text|user message)`)

	exampleCueRe = regexp.MustCompile(`(?i)(示例|例子|举例|例如|比如|样例|范例|示范|example|e\.g\.|for example|for instance|sample|such as)`)

	classificationTaskRe = regexp.MustCompile(`(?i)(分类|归类|抽取|提取|改写|重写|格式化|转换|转成|提炼|归纳|标注|classify|categorize|categorise|extract|rewrite|reformat|format|convert|parse|normalize|normalise|label)`)

	embeddedInputRe = regexp.MustCompile(`(?i)(以下是|下面是|如下是|内容如下|原文如下|这是原文|文字如下|below is|here is|the following is|as follows|below are)`)

	angleTagRe = regexp.MustCompile(`<[a-z_]+>`)

	dateRe    = regexp.MustCompile(`(\d{4}[-/年]\d{1,2}[-/月]\d{1,2}日?|\d{1,2}/\d{1,2}/\d{2,4})`)
	longNumRe = regexp.MustCompile(`\b\d{2,}\b`)
	quotedRe  = regexp.MustCompile(`("[^"\n]{1,24}"|“[^”\n]{1,24}”)`)

	// 数字后面跟着量词、或者前面是「不超过 / 最多」，就是约束里的数量，不算写死的数据。
	quantityUnitRe = regexp.MustCompile(`(?i)^(?:个|条|项|字|词|字符|行|段|秒|分钟|小时|天|次|倍|%|words?\b|chars?\b|characters?\b|items?\b|lines?\b|paragraphs?\b|seconds?\b|minutes?\b|days?\b|times\b)`)
	limitWordRe    = regexp.MustCompile(`(?i)(不超过|不要超过|不多于|最多|至少|不少于|少于|大于|小于|以内|以下|上限|下限|控制在|限制|at most|max|minimum|maximum|no more than|fewer than|more than|within|under)\s*[^0-9]{0,4}$`)
)

// 「输入」小节的占位正文：E01 的自动修与模板重排共用同一份文案，改文案只改这里。
const (
	inputPlaceholderZH = "【待补充：要处理的内容从哪来？例如：{{待处理的文本}}，或说明「用户会贴一段产品说明」。】"
	inputPlaceholderEN = "[TODO: Where does the input come from? e.g. {{input_text}}, or state that the user pastes a product description.]"
)

// inputPlaceholderSection 是缺输入说明时插入的整段「输入」小节（含标题，中英按正文语言取）。
func inputPlaceholderSection(d doc) string {
	return d.placeholder("## 输入\n"+inputPlaceholderZH, "## Input\n"+inputPlaceholderEN)
}

// ruleE01 没说明输入是什么，也没有 {{占位符}}。
func checkE01(d doc) []Finding {
	if len(d.vars) > 0 || inputCueRe.MatchString(d.mask) {
		return nil
	}
	return []Finding{d.finding(ruleE01, sevInfo, invalidSpan, appendBlockFix(d.raw, inputPlaceholderSection(d)))}
}

// ruleE02 分类 / 抽取 / 改写 / 格式化类任务，没给示例。
func checkE02(d doc) []Finding {
	if !classificationTaskRe.MatchString(d.mask) {
		return nil
	}
	// 写明了示例、或者已经给了结构骨架，都算给过例子。
	if exampleCueRe.MatchString(d.mask) || hasStructuredCode(d) || d.hasBraceSkeleton() {
		return nil
	}
	loc := classificationTaskRe.FindStringIndex(d.mask)
	return []Finding{d.finding(ruleE02, sevInfo, span{loc[0], loc[1]}, nil)}
}

// ruleE03 正文里嵌了「以下是…」的输入，却没用 ``` 或尖括号包起来。
func checkE03(d doc) []Finding {
	loc := embeddedInputRe.FindStringIndex(d.mask)
	if loc == nil {
		return nil
	}
	if len(d.code) > 0 || angleTagRe.MatchString(d.mask) {
		return nil
	}
	return []Finding{d.finding(ruleE03, sevInfo, span{loc[0], loc[1]}, nil)}
}

// ruleE04 要求里写死了日期 / 长数字 / 引号里的实体。
//
// 每条 finding 都带一个 replace fix（Auto=true）：把字面量换成 {{占位名}}。
// 同一个字面量在文中出现多次、且每一处都通过上面那套过滤时，一并换掉——
// 参数化要的是「这段文字里的具体值都变成变量」，只换第一处反而更糟。
func checkE04(d doc) []Finding {
	candidates := []e04Hit{}
	for _, kind := range []e04Kind{e04Date, e04Number, e04Quoted} {
		for _, loc := range e04Pattern(kind).FindAllStringIndex(d.mask, -1) {
			candidates = append(candidates, e04Hit{at: span{loc[0], loc[1]}, kind: kind})
		}
	}
	// 位置靠前的优先；同位置按上面的类别顺序（2024-12-19 不再拆成 2024/12/19）。
	for i := 1; i < len(candidates); i++ {
		for j := i; j > 0 && candidates[j].at.start < candidates[j-1].at.start; j-- {
			candidates[j], candidates[j-1] = candidates[j-1], candidates[j]
		}
	}

	hits := []e04Hit{}
	taken := []span{}
	for _, c := range candidates {
		if d.overlapsCode(c.at) || inVars(d.mask, c.at) || limitQuantity(d.mask, c.at) {
			continue
		}
		// 引号里的实体：示例里本来就该有具体值，不在示例区的不算。
		if c.kind == e04Quoted && (d.hasBraceSkeleton() || d.inExample(c.at.start)) {
			continue
		}
		if overlapsSpan(taken, c.at) {
			continue
		}
		text := strings.TrimSpace(d.mask[c.at.start:c.at.end])
		if text == "" {
			continue
		}
		c.text = text
		taken = append(taken, c.at)
		hits = append(hits, c)
	}

	// 同一个字面量可能出现在多处：按首次出现顺序归堆，一堆换一个占位名。
	order := []string{}
	groups := map[string][]e04Hit{}
	for _, h := range hits {
		if _, ok := groups[h.text]; !ok {
			order = append(order, h.text)
		}
		groups[h.text] = append(groups[h.text], h)
	}

	names := newVarNamer(d.vars)
	out := []Finding{}
	for _, text := range order {
		if len(out) >= 3 {
			break
		}
		group := groups[text]
		name := names(group[0].kind)
		edits := make([]edit, 0, len(group))
		for _, h := range group {
			edits = append(edits, edit{start: h.at.start, end: h.at.end, with: "{{" + name + "}}"})
		}
		out = append(out, d.finding(ruleE04, sevInfo, group[0].at, multiEditFix("replace", edits)))
	}
	return out
}

// e04Kind 是 E04 认的三类写死的数据。
type e04Kind int

const (
	e04Date e04Kind = iota
	e04Number
	e04Quoted
)

// e04Pattern 是三类各自的匹配式（顺序即同一位置上谁先占位的优先级）。
func e04Pattern(kind e04Kind) *regexp.Regexp {
	switch kind {
	case e04Date:
		return dateRe
	case e04Number:
		return longNumRe
	default:
		return quotedRe
	}
}

// e04Name 是三类默认的占位名。
func e04Name(kind e04Kind) string {
	switch kind {
	case e04Date:
		return "日期"
	case e04Number:
		return "数字"
	default:
		return "名称"
	}
}

// e04Hit 是一个候选：位置 + 类别 + 命中的字面量。
type e04Hit struct {
	at   span
	kind e04Kind
	text string
}

// newVarNamer 按「同一类的第 1、2、3… 个不同字面量」发占位名：
// 第 1 个用基名（日期），之后加序号（日期2）；基名已被文中占位符占用时顺延。
func newVarNamer(vars []string) func(e04Kind) string {
	used := map[string]bool{}
	for _, v := range vars {
		used[strings.Trim(v, "{}")] = true
	}
	next := map[e04Kind]int{}
	return func(kind e04Kind) string {
		base := e04Name(kind)
		n := next[kind]
		if n < 1 {
			n = 1
		}
		for {
			candidate := base
			if n > 1 {
				candidate = base + strconv.Itoa(n)
			}
			if !used[candidate] {
				used[candidate] = true
				next[kind] = n + 1
				return candidate
			}
			n++
		}
	}
}

// overlapsSpan 判断区间是否与已有区间重叠。
func overlapsSpan(taken []span, at span) bool {
	for _, k := range taken {
		if at.start < k.end && k.start < at.end {
			return true
		}
	}
	return false
}

// limitQuantity 判断一段数字是不是「约束里的数量」（30 字以内 / 不超过 5 条），
// 那属于要求本身，不该当成写死的数据。
func limitQuantity(mask string, s span) bool {
	after := mask[s.end:]
	if len(after) > 12 {
		after = after[:12]
	}
	before := mask[:s.start]
	if len(before) > 24 {
		before = before[len(before)-24:]
	}
	if quantityUnitRe.MatchString(strings.TrimLeft(after, " \t")) {
		return true
	}
	return limitWordRe.MatchString(before)
}

// inExample 判断某个偏移是不是落在示例区：所在行或者最近的标题里有示例线索。
func (d *doc) inExample(offset int) bool {
	lineStart := lineStartOf(d.mask, offset)
	lineEnd := lineEndOf(d.mask, offset)
	if exampleCueRe.MatchString(d.mask[lineStart:lineEnd]) {
		return true
	}
	// 往上找最近的标题行。
	lines := splitTextLines(d.mask[:lineStart])
	for i := len(lines) - 1; i >= 0; i-- {
		if headingLineRe.MatchString(lines[i].text) {
			return exampleCueRe.MatchString(lines[i].text)
		}
	}
	return false
}

// inVars 判断某段字面量是不是落在 {{占位符}} 里。
func inVars(mask string, s span) bool {
	for _, loc := range varRe.FindAllStringIndex(mask, -1) {
		if s.start >= loc[0] && s.end <= loc[1] {
			return true
		}
	}
	return false
}
