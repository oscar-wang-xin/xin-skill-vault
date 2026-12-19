package promptlab

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// 这一层是 L2（本地小模型）与规则引擎之间的接口：把一条 finding 变成
// 「只改这一句」的窄活，再把模型回复套回原文、重新体检、过闸门。
//
// 三道闸门写在 PolishVerdictFor 里，顺序固定：
//  1. 占位符不许丢（{{变量}} 与 <标签> 一个都不能少）；
//  2. 不许把 error 级问题改多；
//  3. 分数至少 +2（低于这个数是噪声，不是改进）。
//
// 闸门不过就退回原文：宁可不采纳，也不要「看着顺眼但更差」的文本。

// 片段上限：整句超过这个字数就不送模型（小模型的上下文装不下，也不值得）。
const polishSnippetLimit = 800

// polishMinGain 是「值得采纳」的最低提分（设计稿 §5.3）。
const polishMinGain = 2

// polishSystemPrompt 是固定 system prompt：只改这一段，不加要求、不改口吻、不解释。
const polishSystemPrompt = "你是提示词校对员。只按指定问题修改【原文片段】，不加新要求、不改口吻、不解释。"

// 闸门的结论（前端按 reason 取文案）。
const (
	polishReasonOK         = "ok"
	polishReasonEmptyReply = "empty_reply"
	polishReasonVarsLost   = "vars_lost"
	polishReasonNewError   = "new_error"
	polishReasonNoGain     = "no_gain"
	polishReasonTooLong    = "too_long"
	// polishReasonNoTarget 是防御性的：这条 finding 没有可定位的位置（前端本不该调）。
	polishReasonNoTarget = "no_target"
)

// PolishTarget 是一次「按诊断单改」的输入：给谁看、看哪一句、怎么问。
type PolishTarget struct {
	Rule       string
	Occurrence int
	Snippet    string // 原文片段 = finding 所在的一整句
	Hint       string // 给模型看的中文问题说明
	System     string // system prompt
	User       string // user prompt（已拼好：问题 + 硬性要求 + 【原文片段】）
}

// PolishVerdict 是模型改完之后过闸门的结论。
//
// Text 永远是「可以落到文本框里的文本」：通过时是新文本，不通过是原文本——
// 调用方不需要自己判断要不要回滚。
type PolishVerdict struct {
	Text     string
	Accepted bool
	Reason   string
	Before   int
	After    int
}

// polishHints 是 rule → 给模型看的中文问题说明。
//
// 这里只写「这一句要怎么改」，不写标题（标题由界面按 rule id 取 i18n），
// 也不重复 design 里的扣分逻辑——模型只需要知道改什么。
var polishHints = map[string]string{
	ruleP01: "有模糊词（大约、尽量、适当…）：把这一句改成可执行、可量化的具体要求，不要保留模糊词。",
	ruleP02: "有空强调词（务必、非常重要、仔细…）：删掉或改得具体。",
	ruleP03: "有客套话（你好、请帮我、谢谢…）：精简成直接的请求。",
	ruleP04: "有重复句：删掉重复，只留一次。",
	ruleP05: "开头指代不清（它、这个、上面…）：把指代对象写明。",
	ruleC02: "只有「不要 X」没有正面的「要 Y」：补上正面要求。",
	ruleC03: "约束之间互相矛盾：把这一句改成不冲突的表述（保留其中一方）。",
	ruleC04: "同一条约束散落多处：合并成一条。",
	ruleE03: "输入没有分隔：把输入用 ``` 或 <input> 包起来。",
	ruleE04: "写死了字面量：换成 {{变量}} 占位符（如 {{日期}}、{{数字}}）。",
	ruleH01: "有零宽字符 / 全角空格 / 多余空行：清掉这些不可见的内容，不改意思。",
	ruleH02: "标点有问题（中文里混了英文标点、引号不配对）：改成配对一致的中文标点，不改意思。",
	ruleH03: "中英文指令混写：统一成同一种语言的指令，不改意思。",
}

// polishHintDefault 是没列表说明时的兜底：只改这一处，别顺手改写。
const polishHintDefault = "按这条问题改这一句：只改问题指出的地方，不加新要求、不改口吻。"

// PolishTargetFor 在 Review(text) 里找 (rule, occurrence)，能定位到一整句才算找到。
//
// 定位不到（没有 span 的规则，如 T01/T03/C01/E01）或者整句超过 800 字时返回 false：
// 界面据此不显示「模型改写」按钮，硬调后端会拿到 error。
func PolishTargetFor(text, rule string, occurrence int) (PolishTarget, bool) {
	target, _, reason := polishTargetFor(text, rule, occurrence)
	return target, reason == ""
}

// PolishVerdictFor 清理模型回复 → 套回原文 → 校验 → 重新体检 → 过闸门。
//
// 任何一步不过都返回 Accepted=false 且 Text 为原文，Reason 说明是哪一步拒的。
func PolishVerdictFor(text, rule string, occurrence int, reply string) PolishVerdict {
	base := reviewCore(text)
	before := base.Score
	reject := func(reason string, after int) PolishVerdict {
		return PolishVerdict{Text: text, Accepted: false, Reason: reason, Before: before, After: after}
	}

	// 直接用这次的体检结果定位：Review 会顺带算一遍「全部采纳后的分数」，
	// 闸门里用不着，没必要多跑那 20 轮。
	_, at, reason := polishTargetIn(base.Findings, text, rule, occurrence)
	if reason != "" {
		return reject(reason, before)
	}

	cleaned := cleanPolishReply(reply)
	if cleaned == "" {
		return reject(polishReasonEmptyReply, before)
	}

	candidate := text[:at.start] + cleaned + text[at.end:]
	if candidate == text {
		return reject(polishReasonNoGain, before)
	}

	after := reviewCore(candidate)
	if len(lostVars(text, candidate)) > 0 {
		return reject(polishReasonVarsLost, after.Score)
	}
	if hasNewError(base.Findings, after.Findings) {
		return reject(polishReasonNewError, after.Score)
	}
	if after.Score < before+polishMinGain {
		return reject(polishReasonNoGain, after.Score)
	}
	return PolishVerdict{
		Text:     candidate,
		Accepted: true,
		Reason:   polishReasonOK,
		Before:   before,
		After:    after.Score,
	}
}

// polishTargetFor 是 PolishTargetFor 的定位入口。
func polishTargetFor(text, rule string, occurrence int) (PolishTarget, span, string) {
	return polishTargetIn(Review(text).Findings, text, rule, occurrence)
}

// polishTargetIn 是 PolishTargetFor / PolishVerdictFor 共用的定位：
// 找 finding → 取整句 → 拼提示词。reason 非空时表示没定位到（值就是拒绝理由）。
func polishTargetIn(findings []Finding, text, rule string, occurrence int) (PolishTarget, span, string) {
	for _, f := range findings {
		if f.Rule != rule || f.Occurrence != occurrence {
			continue
		}
		if f.SpanStart < 0 || f.SpanEnd <= f.SpanStart || f.SpanEnd > len(text) {
			// 没有定位区间的规则（缺输出格式、缺兜底说明…）不能「按句子改」。
			return PolishTarget{}, span{}, polishReasonNoTarget
		}
		at, ok := sentenceSpan(text, span{start: f.SpanStart, end: f.SpanEnd})
		if !ok {
			return PolishTarget{}, span{}, polishReasonNoTarget
		}
		snippet := text[at.start:at.end]
		if utf8len(snippet) > polishSnippetLimit {
			return PolishTarget{}, span{}, polishReasonTooLong
		}
		hint := polishHint(rule)
		return PolishTarget{
			Rule:       rule,
			Occurrence: occurrence,
			Snippet:    snippet,
			Hint:       hint,
			System:     polishSystemPrompt,
			User:       polishUserPrompt(hint, snippet),
		}, at, ""
	}
	return PolishTarget{}, span{}, polishReasonNoTarget
}

// polishHint 取一条 rule 的中文说明，没列表就兜底。
func polishHint(rule string) string {
	if hint, ok := polishHints[rule]; ok {
		return hint
	}
	return polishHintDefault
}

// polishUserPrompt 拼 user prompt：问题 + 硬性要求 + 原文片段。
func polishUserPrompt(hint, snippet string) string {
	return "问题：" + hint + "\n" +
		"硬性要求：只输出修改后的片段；保留所有 {{占位符}} 与 ```代码块```；不要输出任何说明。\n\n" +
		"【原文片段】\n" + snippet
}

// sentenceSpan 把 finding 的 span 扩成「它所在的整句」：
// 向左扫到上一个句读之后，向右扫到下一个句读（含该标点），再按空白收紧。
//
// 给模型一个光秃秃的 span（比如「尽量」两个字）它没法改；给整句才改得动。
func sentenceSpan(text string, s span) (span, bool) {
	if s.start < 0 || s.end <= s.start || s.end > len(text) {
		return span{}, false
	}

	start := s.start
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		if polishBreak(r) {
			break
		}
		start -= size
	}

	end := s.end
	for end < len(text) {
		r, size := utf8.DecodeRuneInString(text[end:])
		end += size
		if polishBreak(r) {
			break
		}
	}

	// trim 首尾空白：句读后面的换行不该算进片段里。
	for start < end {
		r, size := utf8.DecodeRuneInString(text[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		start += size
	}
	for end > start {
		r, size := utf8.DecodeLastRuneInString(text[:end])
		if !unicode.IsSpace(r) {
			break
		}
		end -= size
	}
	if end <= start {
		return span{}, false
	}
	return span{start: start, end: end}, true
}

// polishBreak 判断是不是句子的边界：四个句末标点 + 换行。
func polishBreak(r rune) bool {
	return r == '\n' || r == '\r' || isSentenceEnd(r)
}

// cleanPolishReply 清理模型回复：去首尾空白，整段被 ``` 围栏包着就剥掉围栏
// （```text / ```markdown 这类语言标记一并去掉）。
func cleanPolishReply(reply string) string {
	s := strings.TrimSpace(reply)
	if len(s) >= 6 && strings.HasPrefix(s, "```") && strings.HasSuffix(s, "```") {
		inner := s[3 : len(s)-3]
		if at := strings.IndexByte(inner, '\n'); at >= 0 && looksLikeFenceInfo(inner[:at]) {
			inner = inner[at+1:]
		}
		s = strings.TrimSpace(inner)
	}
	return s
}

// looksLikeFenceInfo 判断围栏第一行是不是语言标记（空行、text、markdown…）。
func looksLikeFenceInfo(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" {
		return true
	}
	if utf8len(s) > 16 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '-' || r == '+' || r == '#' || r == '.':
		default:
			return false
		}
	}
	return true
}

// lostVars 返回原文里有、新文本里丢掉的占位符。
func lostVars(before, after string) []string {
	lost := []string{}
	for _, v := range newDoc(before).vars {
		if !strings.Contains(after, v) {
			lost = append(lost, v)
		}
	}
	return lost
}

// hasNewError 判断新文本有没有多出 error 级问题（同一个 rule 已经报过就不算多）。
func hasNewError(before, after []Finding) bool {
	seen := map[string]bool{}
	for _, f := range before {
		if f.Severity == sevError {
			seen[f.Rule] = true
		}
	}
	for _, f := range after {
		if f.Severity == sevError && !seen[f.Rule] {
			return true
		}
	}
	return false
}
