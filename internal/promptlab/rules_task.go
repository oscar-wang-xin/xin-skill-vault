package promptlab

import (
	"regexp"
	"strings"
)

// taskVerbsZH 是「任务动词」的中文词表：出现任意一个就说明这段文字交代了要干什么。
var taskVerbsZH = []string{
	"写", "撰写", "生成", "分析", "总结", "提取", "改写", "重写", "翻译", "比较", "对比",
	"评估", "设计", "检查", "列出", "列举", "分类", "归类", "判断", "整理", "归纳", "输出",
	"给出", "推荐", "优化", "解释", "说明", "起草", "润色", "校对", "审查", "创建", "编写",
	"制作", "制定", "找出", "标记", "提炼", "排版", "排序", "拆解", "复盘", "转换", "转成",
	"评审", "核查", "划分", "打分", "统计",
}

var (
	taskVerbRe = regexp.MustCompile(`(?i)\b(write|generate|analyse|analyze|analysis|summar(?:y|ise|ize)|extract|rewrite|translate|compare|evaluate|assess|design|check|list|classify|categorize|categorise|judge|output|recommend|optimi[sz]e|explain|describe|draft|polish|proofread|review|create|build|produce|make|find|identify|format|sort|plan|brainstorm|outline|score|rate|convert|fix|refactor|debug|correct|rank|group|map|turn)\b`)

	outputTraceRe = regexp.MustCompile(`(?i)(输出|格式|返回|表格|字数|要点|分点|条目|小节|json|markdown|csv|yaml|xml|` +
		`\boutput\b|\bformat\b|\breturn\b|\btable\b|\bbullets?\b|\bword count\b|\bwords\b|\bchars?\b|\bcharacters?\b|\bitems\b)`)

	jsonRe   = regexp.MustCompile(`(?i)\bjson\b`)
	fieldsRe = regexp.MustCompile(`(?i)(字段|键名|键值|field|key\b|column|属性|schema|\be\.g\b|示例|例子|例如|比如|样例|example|sample|for instance)`)
	roleRe   = regexp.MustCompile(`(?i)(你是|你是一位|你是一名|你作为|作为一个|作为一名|扮演|角色设定|角色是|你的身份|act as|acting as|you are|as an? (?:expert|assistant|engineer|editor|analyst|writer|reviewer)|persona|your role)`)

	structuredCodeRe = regexp.MustCompile(`[{}\[\]|]|^\s*(?:[-*+]|\d+[.)])\s+`)

	// ATX 标题整行（T01 判断任务句时不算标题里的词）。
	headingOnlyRe = regexp.MustCompile(`(?m)^[ \t]*#{1,6}[^\n]*$`)
)

// ruleT01 检查前 200 字里有没有任务动词。
//
// 标题行和「信息不足时直接说明」这类兜底句不算任务交代，先抹掉再找，
// 否则插入占位小节之后这条错误会凭空消失。
func checkT01(d doc) []Finding {
	head := headingOnlyRe.ReplaceAllString(d.pref(200), " ")
	head = fallbackRe.ReplaceAllString(head, " ")
	if hasTaskVerb(head) {
		return nil
	}
	return []Finding{d.finding(ruleT01, sevError, invalidSpan, nil)}
}

func hasTaskVerb(text string) bool {
	for _, verb := range taskVerbsZH {
		if strings.Contains(text, verb) {
			return true
		}
	}
	return taskVerbRe.MatchString(text)
}

// ruleT02 长文没有任何结构：既没标题也没列表。
func checkT02(d doc) []Finding {
	if d.stats.Chars <= 600 || d.stats.HasHeading || d.stats.HasList {
		return nil
	}
	return []Finding{d.finding(ruleT02, sevWarn, invalidSpan, nil)}
}

// 「输出格式」小节的占位正文：T03 的自动修与模板重排共用同一份文案，改文案只改这里。
const (
	outputPlaceholderZH = "【待补充：用什么形式返回？例如：JSON，字段 id/title/reason；或 5 条以内的列表，每条 ≤ 30 字。】"
	outputPlaceholderEN = "[TODO: What form should the answer take? e.g. JSON with fields id/title/reason, or a list of at most 5 items, each ≤ 30 words.]"
)

// outputPlaceholderSection 是缺输出格式时插入的整段「输出格式」小节（含标题，中英按正文语言取）。
func outputPlaceholderSection(d doc) string {
	return d.placeholder("## 输出格式\n"+outputPlaceholderZH, "## Output format\n"+outputPlaceholderEN)
}

// ruleT03 找不到任何输出格式的痕迹。
func checkT03(d doc) []Finding {
	if outputTraceRe.MatchString(d.mask) || hasStructuredCode(d) {
		return nil
	}
	return []Finding{d.finding(ruleT03, sevWarn, invalidSpan, appendBlockFix(d.raw, outputPlaceholderSection(d)))}
}

// hasStructuredCode 代码块里出现花括号 / 竖线表格 / 列表，基本可以当成输出了样子。
func hasStructuredCode(d doc) bool {
	for _, s := range d.code {
		if structuredCodeRe.MatchString(d.raw[s.start:s.end]) {
			return true
		}
	}
	return false
}

// ruleT04 要求 JSON，但没给字段名也没给示例。
func checkT04(d doc) []Finding {
	if !jsonRe.MatchString(d.mask) {
		return nil
	}
	if fieldsRe.MatchString(d.mask) {
		return nil
	}
	// 正文里出现过花括号或者有代码块，都算「给过骨架」。
	if hasStructuredCode(d) || d.hasBraceSkeleton() {
		return nil
	}
	return []Finding{d.finding(ruleT04, sevWarn, invalidSpan, nil)}
}

// hasBraceSkeleton 判断正文里有没有 JSON 骨架（{{占位符}} 里的花括号不算）。
func (d *doc) hasBraceSkeleton() bool {
	if !strings.ContainsAny(d.mask, "{}") {
		return false
	}
	rest := varRe.ReplaceAllString(d.mask, " ")
	return strings.ContainsAny(rest, "{}")
}

// ruleT05 没有角色设定（只提示，不扣分）。
func checkT05(d doc) []Finding {
	if roleRe.MatchString(d.mask) {
		return nil
	}
	return []Finding{d.finding(ruleT05, sevInfo, invalidSpan, nil)}
}
