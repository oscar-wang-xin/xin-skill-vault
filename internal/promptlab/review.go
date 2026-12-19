package promptlab

import "sort"

// 规则 id（对齐设计稿 §3.2）。
const (
	ruleT01 = "T01"
	ruleT02 = "T02"
	ruleT03 = "T03"
	ruleT04 = "T04"
	ruleT05 = "T05"
	ruleC01 = "C01"
	ruleC02 = "C02"
	ruleC03 = "C03"
	ruleC04 = "C04"
	ruleP01 = "P01"
	ruleP02 = "P02"
	ruleP03 = "P03"
	ruleP04 = "P04"
	ruleP05 = "P05"
	ruleE01 = "E01"
	ruleE02 = "E02"
	ruleE03 = "E03"
	ruleE04 = "E04"
	ruleH01 = "H01"
	ruleH02 = "H02"
	ruleH03 = "H03"
)

// 严重度。
const (
	sevError = "error"
	sevWarn  = "warn"
	sevInfo  = "info"
)

// 六个维度与各自满分（合计 100）。
const (
	dimTask       = "task"
	dimOutput     = "output"
	dimConstraint = "constraint"
	dimContext    = "context"
	dimPrecision  = "precision"
	dimStructure  = "structure"
)

// Fix 描述一次确定性改写。Kind 只有 replace / insert / delete 三种；
// Auto 为 true 表示属于「安全清理」，可以进「全部采纳」。
type Fix struct {
	Kind string `json:"kind"`
	Auto bool   `json:"auto"`

	edits []edit
}

// edit 是一次字节区间的替换；insert 等价于 start == end。
type edit struct {
	start int
	end   int
	with  string
}

// Finding 是一条体检结果。标题与说明由前端按 rule id 取 i18n，
// 这里只给结构化字段。
type Finding struct {
	Rule       string `json:"rule"`
	Severity   string `json:"severity"`
	SpanStart  int    `json:"spanStart"`
	SpanEnd    int    `json:"spanEnd"`
	Quote      string `json:"quote,omitempty"`
	Occurrence int    `json:"occurrence"`
	Fix        *Fix   `json:"fix,omitempty"`
}

// Dimension 是六维评分里的一维。
type Dimension struct {
	Key string `json:"key"`
	Got int    `json:"got"`
	Max int    `json:"max"`
}

// Stats 是原文的粗估指标。
type Stats struct {
	Chars      int  `json:"chars"`
	Lines      int  `json:"lines"`
	Paragraphs int  `json:"paragraphs"`
	EstTokens  int  `json:"estTokens"`
	HasHeading bool `json:"hasHeading"`
	HasList    bool `json:"hasList"`
}

// ReviewResult 是一次体检的完整结果。
//
// 注意：Go 里类型和函数不能同名，所以这个类型叫 ReviewResult（设计稿 §6 里的
// 叫法），对外入口函数仍然叫 Review(text)。
type ReviewResult struct {
	Score     int         `json:"score"`
	Level     string      `json:"level"`
	Potential int         `json:"potential"`
	Dims      []Dimension `json:"dims"`
	Findings  []Finding   `json:"findings"`
	Stats     Stats       `json:"stats"`
	Vars      []string    `json:"vars"`
}

// RewriteResult 是一次改写的结果，附带新文本的体检。
type RewriteResult struct {
	Text    string       `json:"text"`
	Applied []string     `json:"applied"`
	Changed bool         `json:"changed"`
	Review  ReviewResult `json:"review"`
}

// Review 体检一段提示词：21 条规则 + 6 维评分 + 潜在分数。
func Review(text string) ReviewResult {
	r := reviewCore(text)
	if isBlank(text) {
		return r
	}
	r.Potential = potentialScore(text)
	return r
}

// reviewCore 只跑规则与计分，不递归算潜在分数——供 Review 内部调用。
func reviewCore(text string) ReviewResult {
	out := ReviewResult{
		Dims:     []Dimension{},
		Findings: []Finding{},
		Vars:     []string{},
	}
	if isBlank(text) {
		// 空文本不打分也不报错：六个维度全 0，让前端直接走引导空态。
		for _, key := range []string{dimTask, dimOutput, dimConstraint, dimContext, dimPrecision, dimStructure} {
			out.Dims = append(out.Dims, Dimension{Key: key, Got: 0, Max: 0})
		}
		out.Level = "D"
		return out
	}

	d := newDoc(text)
	out.Stats = d.stats
	out.Vars = d.vars

	raw := []Finding{}
	for _, group := range [][]func(doc) []Finding{
		{checkT01, checkT02, checkT03, checkT04, checkT05},
		{checkC01, checkC02, checkC03, checkC04},
		{checkP01, checkP02, checkP03, checkP04, checkP05},
		{checkE01, checkE02, checkE03, checkE04},
		{checkH01, checkH02, checkH03},
	} {
		for _, fn := range group {
			raw = append(raw, fn(d)...)
		}
	}

	// Occurrence 按规则内部的出现顺序编号（0 起），排序不改变它。
	seen := map[string]int{}
	for i := range raw {
		rule := raw[i].Rule
		raw[i].Occurrence = seen[rule]
		seen[rule]++
	}
	sortFindings(raw)

	out.Findings = raw
	out.Dims, out.Score = scoreOf(raw)
	out.Level = levelOf(out.Score)
	return out
}

// sortFindings 按 error → warn → info 排，同级按原文位置；
// 没有位置的（SpanStart < 0）排在同级最后，顺序对同一份输入稳定。
func sortFindings(list []Finding) {
	rank := map[string]int{sevError: 0, sevWarn: 1, sevInfo: 2}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if rank[a.Severity] != rank[b.Severity] {
			return rank[a.Severity] < rank[b.Severity]
		}
		aKnown, bKnown := a.SpanStart >= 0, b.SpanStart >= 0
		if aKnown != bKnown {
			return aKnown
		}
		if aKnown && a.SpanStart != b.SpanStart {
			return a.SpanStart < b.SpanStart
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		return a.Occurrence < b.Occurrence
	})
}

// scoreOf 按设计稿 §3.3 扣分：命中就扣，每维夹到 [0, 满分]。
func scoreOf(findings []Finding) ([]Dimension, int) {
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.Rule]++
	}
	hit := func(rule string) bool { return counts[rule] > 0 }

	task := 25
	if hit(ruleT01) {
		// 没有任务句，这一维直接按 0 算。
		task = 0
	}

	output := 20
	if hit(ruleT03) {
		output -= 14
	}
	if hit(ruleT04) {
		output -= 6
	}

	constraint := 15
	if hit(ruleC03) {
		constraint -= 15
	}
	if hit(ruleC01) {
		constraint -= 4
	}
	if hit(ruleC02) {
		constraint -= 3
	}
	if hit(ruleC04) {
		constraint -= 2
	}

	context := 15
	if hit(ruleE01) {
		context -= 5
	}
	if hit(ruleE02) {
		context -= 5
	}
	if hit(ruleE03) {
		context -= 3
	}
	if hit(ruleE04) {
		context -= 2
	}

	precision := 15
	if n := counts[ruleP01]; n > 0 {
		penalty := n * 2
		if penalty > 8 {
			penalty = 8
		}
		precision -= penalty
	}
	if hit(ruleP02) {
		precision -= 2
	}
	if hit(ruleP03) {
		precision -= 2
	}
	if n := counts[ruleP04]; n > 0 {
		precision -= 2 * n
	}
	if hit(ruleP05) {
		precision -= 2
	}

	structure := 10
	if hit(ruleT02) {
		structure -= 6
	}
	if hit(ruleH01) {
		structure -= 2
	}
	if hit(ruleH02) {
		structure -= 2
	}
	if hit(ruleH03) {
		structure -= 2
	}

	dims := []Dimension{
		clampDim(dimTask, task, 25),
		clampDim(dimOutput, output, 20),
		clampDim(dimConstraint, constraint, 15),
		clampDim(dimContext, context, 15),
		clampDim(dimPrecision, precision, 15),
		clampDim(dimStructure, structure, 10),
	}
	score := 0
	for _, dim := range dims {
		score += dim.Got
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return dims, score
}

func clampDim(key string, got, max int) Dimension {
	if got < 0 {
		got = 0
	}
	if got > max {
		got = max
	}
	return Dimension{Key: key, Got: got, Max: max}
}

// levelOf 等级：A ≥ 85，B ≥ 70，C ≥ 50，其余 D。
func levelOf(score int) string {
	switch {
	case score >= 85:
		return "A"
	case score >= 70:
		return "B"
	case score >= 50:
		return "C"
	default:
		return "D"
	}
}

// hit 造一条 finding：s 无效时不带位置，也不带 quote。
func (d *doc) finding(rule, severity string, s span, fix *Fix) Finding {
	f := Finding{Rule: rule, Severity: severity, SpanStart: -1, SpanEnd: -1, Fix: fix}
	if s.start >= 0 && s.end <= len(d.raw) && s.end > s.start {
		f.SpanStart = s.start
		f.SpanEnd = s.end
		f.Quote = quoteOf(d.raw, s)
	}
	return f
}

// placeholder 决定插入的占位文案用中文还是英文：正文中文为主就中文。
func (d *doc) placeholder(zh, en string) string {
	if d.cjk*3 >= utf8len(d.raw) {
		return zh
	}
	return en
}

// utf8len 是「字符数」的轻量写法，避免在多处重复 import unicode/utf8。
func utf8len(text string) int {
	count := 0
	for range text {
		count++
	}
	return count
}
