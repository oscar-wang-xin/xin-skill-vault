package promptlab

import (
	"regexp"
	"sort"
	"strings"
)

var (
	fallbackRe = regexp.MustCompile(`(?i)(信息不足|信息不全|信息缺失|缺少信息|信息不够|不确定|无法确定|不清楚|不知道|不要编造|不要猜测|不要臆造|不要虚构|不要杜撰|不要瞎编|如实说明|直接说明|标明不确定|留空|insufficient|not enough information|if (?:you are )?unsure|if uncertain|if you (?:do not|don't) know|don'?t know|do not (?:make up|fabricate|guess)|don'?t (?:make up|fabricate|guess)|fabricat|unknown|missing)`)

	negativeRe = regexp.MustCompile(`(?i)(不要|不能|不可|不许|不准|不宜|别把|别再|禁止|严禁|避免|切勿|请勿|勿|不得|\b(?:don'?t|do not|never|avoid|must not|should not|no longer|without)\b)`)
	positiveRe = regexp.MustCompile(`(?i)(必须|应该|需要|请把|请将|请列|请给|要求|采用|使用|输出|给出|保持|确保|按照|遵循|优先|至少|不超过|\b(?:must|should|need to|require[sd]?|use|include|ensure|output|provide|give|keep|follow|prefer|at most)\b)`)

	// C03 成对矛盾：第二项才是「冲突点」，span 指向它。
	contradictionPairs = []struct {
		what string
		a    *regexp.Regexp
		b    *regexp.Regexp
	}{
		{
			what: "简洁↔详细",
			a:    regexp.MustCompile(`(?i)(简洁|简短|精简|简明|精炼|不要太长|尽量短|越短越好|\bconcise\b|\bbrief\b|\bkeep it short\b|\bshort(?:er)?\b)`),
			b:    regexp.MustCompile(`(?i)(详细|详尽|全面|完整|深入|细致|巨细靡遗|\bdetailed\b|\bcomprehensive\b|\bthorough(?:ly)?\b|\bin depth\b|\bin detail\b)`),
		},
		{
			what: "只输出 JSON↔用表格",
			a:    regexp.MustCompile(`(?i)(只输出.{0,8}(json|JSON)|仅输出.{0,8}(json|JSON)|只返回.{0,8}(json|JSON)|(?:only|solely)\s+(?:output|return)\s+.{0,8}json|json\s+only)`),
			b:    regexp.MustCompile(`(?i)(用表格|以表格|表格形式|表格输出|做表格|\btable format\b|\bas a table\b|\bmarkdown table\b)`),
		},
		{
			what: "不要解释↔说明理由",
			a:    regexp.MustCompile(`(?i)(不要解释|无需解释|不用解释|不要说明|不要给出解释|不必解释|\bno explanation\b|\bwithout explanation\b|don'?t explain|\bno reasoning\b)`),
			b:    regexp.MustCompile(`(?i)(说明理由|解释理由|给出理由|说明原因|解释原因|说明依据|并解释|解释一下|说明为什么|\bexplain why\b|\bexplain your reasoning\b|\bexplain the reason\b|\bwith reasoning\b|\bjustify\b)`),
		},
		{
			what: "用中文↔用英文",
			a:    regexp.MustCompile(`(?i)(用中文|中文回答|中文输出|中文作答|\bin chinese\b|\brespond in chinese\b|\banswer in chinese\b)`),
			b:    regexp.MustCompile(`(?i)(用英文|英文回答|英文输出|英文作答|\bin english\b|\brespond in english\b|\banswer in english\b)`),
		},
	}

	// 「不超过 200 字 / max 200 words」这类字数上限，用来比对两个不同的上限。
	blankSplitRe  = regexp.MustCompile(`\n[ \t]*\n`)
	clauseSplitRe = regexp.MustCompile("[，。；、,.;!?！？:：\n]+")
	wordCapRe     = regexp.MustCompile(`(?i)(?:不超过|不要超过|最多|至多|控制在|限制在|at most|max(?:imum)?|no more than|under|within)\s*(\d{1,5})\s*(?:个)?\s*(?:字|词|字符|words?|characters?|chars?)`)
	wordCapRe2    = regexp.MustCompile(`(\d{1,5})\s*(?:字以内|字以下|字左右以内|words?\s+(?:or\s+)?(?:less|max|maximum)|characters?\s+(?:or\s+)?(?:less|max|maximum))`)
	wordCapRe3    = regexp.MustCompile(`(\d{1,5})\s*(?:字|词)(?:以内|以下|之内)`)
)

// ruleC01 没写「信息不足 / 不确定时怎么办」。
func checkC01(d doc) []Finding {
	if fallbackRe.MatchString(d.mask) {
		return nil
	}
	line := d.placeholder(
		"信息不足时直接说明，不要编造。",
		"If information is missing, say so directly instead of making it up.",
	)
	return []Finding{d.finding(ruleC01, sevInfo, invalidSpan, appendBlockFix(d.raw, line))}
}

// ruleC02 只有「不要 X」，没有正面要求。
//
// 按分句判断：含否定词的句子算「禁止」，不含否定词、又交代了要做什么的
// 句子才算「正面要求」——「不要写得太长」里的「写」是被否定的，不算。
func checkC02(d doc) []Finding {
	loc := negativeRe.FindStringIndex(d.mask)
	if loc == nil {
		return nil
	}
	hasPositive := false
	for _, clause := range clauseSplitRe.Split(d.mask, -1) {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		if negativeRe.MatchString(clause) {
			rest := negativeRe.ReplaceAllString(clause, " ")
			if positiveRe.MatchString(rest) {
				hasPositive = true
				break
			}
			continue
		}
		if positiveRe.MatchString(clause) || hasTaskVerb(clause) {
			hasPositive = true
			break
		}
	}
	if hasPositive {
		return nil
	}
	return []Finding{d.finding(ruleC02, sevInfo, span{loc[0], loc[1]}, nil)}
}

// ruleC03 成对矛盾（拦路级）。
func checkC03(d doc) []Finding {
	out := []Finding{}
	for _, pair := range contradictionPairs {
		a := pair.a.FindStringIndex(d.mask)
		if a == nil {
			continue
		}
		b := pair.b.FindStringIndex(d.mask)
		if b == nil {
			continue
		}
		out = append(out, d.finding(ruleC03, sevError, span{b[0], b[1]}, nil))
	}

	// 两个不同的字数上限也算矛盾。「每条 ≤ 30 字」和「整体 ≤ 400 字」不是矛盾，
	// 所以先按「单条 / 整体」分组再比。
	perItem := map[int]span{}
	total := map[int]span{}
	for _, c := range wordCaps(d.mask) {
		if c.perItem {
			perItem[c.value] = c.at
		} else {
			total[c.value] = c.at
		}
	}
	for _, group := range []map[int]span{perItem, total} {
		if len(group) < 2 {
			continue
		}
		values := make([]int, 0, len(group))
		for v := range group {
			values = append(values, v)
		}
		sort.Ints(values)
		out = append(out, d.finding(ruleC03, sevError, group[values[1]], nil))
	}
	return out
}

type wordCap struct {
	value   int
	at      span
	perItem bool
}

// perItemCapRe 判断这个上限是不是「每条 / 每项」级别的限制。
var perItemCapRe = regexp.MustCompile(`(?i)(每条|每项|每个|每一|每次|每段|每句|单条|单项|\beach\b|\bper\b|\bevery\b)\s*[^0-9]{0,10}$`)

// wordCaps 找出所有字数上限的数值，按出现顺序返回。
func wordCaps(mask string) []wordCap {
	out := []wordCap{}
	for _, re := range []*regexp.Regexp{wordCapRe, wordCapRe2, wordCapRe3} {
		for _, loc := range re.FindAllStringSubmatchIndex(mask, -1) {
			if len(loc) < 4 || loc[2] < 0 {
				continue
			}
			value := atoiSafe(mask[loc[2]:loc[3]])
			if value <= 0 {
				continue
			}
			before := mask[:loc[0]]
			if len(before) > 32 {
				before = before[len(before)-32:]
			}
			out = append(out, wordCap{
				value:   value,
				at:      span{loc[0], loc[1]},
				perItem: perItemCapRe.MatchString(before),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].at.start != out[j].at.start {
			return out[i].at.start < out[j].at.start
		}
		return out[i].at.end > out[j].at.end
	})
	// 同一个位置被多条正则命中时只留一个。
	deduped := out[:0]
	for i, c := range out {
		if i > 0 && c.at.start == out[i-1].at.start {
			continue
		}
		deduped = append(deduped, c)
	}
	return deduped
}

func atoiSafe(text string) int {
	value := 0
	for _, r := range text {
		if r < '0' || r > '9' {
			return value
		}
		value = value*10 + int(r-'0')
		if value > 1_000_000 {
			return 0
		}
	}
	return value
}

// ruleC04 「不要 X」这类约束散落在 ≥3 个地方（按小节分组，没有标题就按段落）。
func checkC04(d doc) []Finding {
	hit := 0
	for _, g := range d.groupBySection() {
		if negativeRe.MatchString(g) {
			hit++
		}
	}
	if hit >= 3 {
		return []Finding{d.finding(ruleC04, sevInfo, invalidSpan, nil)}
	}
	return nil
}

// groupBySection 把正文按 ATX 标题切块；没有标题时退化成按空行分段。
func (d *doc) groupBySection() []string {
	if countHeadings(d.mask) == 0 {
		out := []string{}
		for _, block := range blankSplitRe.Split(d.mask, -1) {
			if strings.TrimSpace(block) != "" {
				out = append(out, block)
			}
		}
		return out
	}
	lines := splitTextLines(d.mask)
	out := []string{}
	current := strings.Builder{}
	for _, line := range lines {
		if headingLineRe.MatchString(line.text) && strings.TrimSpace(current.String()) != "" {
			out = append(out, current.String())
			current.Reset()
		}
		current.WriteString(line.text)
		current.WriteString("\n")
	}
	if strings.TrimSpace(current.String()) != "" {
		out = append(out, current.String())
	}
	return out
}

func countHeadings(mask string) int {
	return len(headingLineRe.FindAllStringIndex(mask, -1))
}
