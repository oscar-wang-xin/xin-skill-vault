package promptlab

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"
)

// readSample 读 testdata 里的一份样本。样本是纯文本，前后不留空行。
func readSample(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("读样本 %s 失败: %v", name, err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// ruleSet 把 findings 收成「rule → 条数」，方便断言命中与不命中。
func ruleSet(findings []Finding) map[string]int {
	out := map[string]int{}
	for _, f := range findings {
		out[f.Rule]++
	}
	return out
}

// rulesOf 直接对一段文本取「rule → 条数」。
func rulesOf(text string) map[string]int {
	return ruleSet(Review(text).Findings)
}

func ruleNames(findings []Finding) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, f := range findings {
		if seen[f.Rule] {
			continue
		}
		seen[f.Rule] = true
		out = append(out, f.Rule)
	}
	sort.Strings(out)
	return out
}

// 5 个差样本 + 5 个好样本。want / forbid 只钉「必须报」和「绝不能报」，
// 分数给区间——规则微调时区间能容忍小幅波动，命中集合不会撒谎。
var samples = []struct {
	file       string
	want       []string
	forbid     []string
	minScore   int
	maxScore   int
	minBoosted int // 采纳全部可修项后至少能到几分
}{
	{
		file:       "bad-01-vague.txt",
		want:       []string{"T01", "T03", "T05", "C01", "C02", "P01", "P03", "E01"},
		forbid:     []string{"T02", "T04"},
		minScore:   0,
		maxScore:   60,
		minBoosted: 60,
	},
	{
		file:       "bad-02-long-prose.txt",
		want:       []string{"T02", "T03", "T05", "C01", "P01", "P02", "P03", "P04", "E01", "E04"},
		forbid:     []string{"T01", "C03"},
		minScore:   0,
		maxScore:   70,
		minBoosted: 60,
	},
	{
		file:       "bad-03-json-no-fields.txt",
		want:       []string{"T04", "T05", "C01", "P01", "P02", "P03"},
		forbid:     []string{"T01", "T03", "E01"},
		minScore:   60,
		maxScore:   90,
		minBoosted: 80,
	},
	{
		file:       "bad-04-contradiction.txt",
		want:       []string{"C03", "T04"},
		forbid:     []string{"T01"},
		minScore:   0,
		maxScore:   80,
		minBoosted: 79,
	},
	{
		file:       "bad-05-mixed-hygiene.txt",
		want:       []string{"H02", "H03", "P01", "P02", "P03", "E03"},
		forbid:     []string{"T01"},
		minScore:   0,
		maxScore:   80,
		minBoosted: 70,
	},
	{
		file:       "good-01-structured.txt",
		want:       []string{},
		forbid:     []string{"T01", "T02", "T03", "T04", "C01", "C02", "C03", "C04", "P01", "P02", "P03", "P04", "E01", "E02", "E03", "E04", "H01", "H02", "H03"},
		minScore:   95,
		maxScore:   100,
		minBoosted: 95,
	},
	{
		file:       "good-02-long-structured.txt",
		want:       []string{},
		forbid:     []string{"T01", "T02", "T03", "T04", "T05", "C01", "C02", "C03", "C04", "P01", "P02", "P03", "P04", "P05", "E01", "E02", "E03", "E04", "H01", "H02", "H03"},
		minScore:   95,
		maxScore:   100,
		minBoosted: 95,
	},
	{
		file:       "good-03-codeblock.txt",
		want:       []string{},
		forbid:     []string{"T01", "T02", "T03", "T04", "T05", "C01", "C02", "C03", "C04", "P01", "P02", "P03", "P04", "P05", "E01", "E02", "E03", "E04", "H01", "H02", "H03"},
		minScore:   95,
		maxScore:   100,
		minBoosted: 95,
	},
	{
		file:       "good-04-english.txt",
		want:       []string{},
		forbid:     []string{"T01", "T02", "T03", "T04", "T05", "C01", "C02", "C03", "C04", "P01", "P02", "P03", "P04", "P05", "E01", "E02", "E03", "E04", "H01", "H02", "H03"},
		minScore:   95,
		maxScore:   100,
		minBoosted: 95,
	},
	{
		file:       "good-05-short.txt",
		want:       []string{"T05"},
		forbid:     []string{"T01", "T02", "T03", "T04", "C01", "C02", "C03", "C04", "P01", "P02", "P03", "P04", "E01", "E02", "E03", "E04", "H01", "H02", "H03"},
		minScore:   95,
		maxScore:   100,
		minBoosted: 95,
	},
}

func TestSamples(t *testing.T) {
	for _, tc := range samples {
		t.Run(tc.file, func(t *testing.T) {
			text := readSample(t, tc.file)
			rev := Review(text)
			got := ruleSet(rev.Findings)
			t.Logf("score=%d level=%s potential=%d chars=%d lines=%d paras=%d tokens=%d rules=%v vars=%v",
				rev.Score, rev.Level, rev.Potential, rev.Stats.Chars, rev.Stats.Lines,
				rev.Stats.Paragraphs, rev.Stats.EstTokens, ruleNames(rev.Findings), rev.Vars)
			for _, f := range rev.Findings {
				t.Logf("  %s/%d %s span=[%d,%d] quote=%q fix=%v", f.Rule, f.Occurrence, f.Severity, f.SpanStart, f.SpanEnd, f.Quote, fixSummary(f.Fix))
			}

			for _, rule := range tc.want {
				if got[rule] == 0 {
					t.Errorf("期望命中 %s，实际没有；命中集合=%v", rule, ruleNames(rev.Findings))
				}
			}
			for _, rule := range tc.forbid {
				if got[rule] > 0 {
					t.Errorf("不该命中 %s，实际命中 %d 条", rule, got[rule])
				}
			}
			if rev.Score < tc.minScore || rev.Score > tc.maxScore {
				t.Errorf("分数 %d 不在 [%d, %d] 内", rev.Score, tc.minScore, tc.maxScore)
			}
			if rev.Potential < tc.minBoosted {
				t.Errorf("采纳全部可修项后预计 %d 分，低于下限 %d", rev.Potential, tc.minBoosted)
			}
			if rev.Potential < rev.Score {
				t.Errorf("潜在分数 %d 不应低于当前分数 %d", rev.Potential, rev.Score)
			}
		})
	}
}

func fixSummary(f *Fix) string {
	if f == nil {
		return "-"
	}
	return f.Kind
}

func TestEmptyText(t *testing.T) {
	for _, text := range []string{"", "   ", "\n\n\n", "\t\n  \n"} {
		rev := Review(text)
		if rev.Score != 0 || rev.Potential != 0 {
			t.Errorf("空文本 %q 分数应为 0/0，得到 %d/%d", text, rev.Score, rev.Potential)
		}
		if len(rev.Findings) != 0 {
			t.Errorf("空文本 %q 不该有 findings，得到 %d 条", text, len(rev.Findings))
		}
		if len(rev.Dims) != 6 {
			t.Fatalf("空文本 %q 应返回 6 个维度，得到 %d 个", text, len(rev.Dims))
		}
		for _, dim := range rev.Dims {
			if dim.Got != 0 || dim.Max != 0 {
				t.Errorf("空文本的维度 %s 应为 0/0，得到 %d/%d", dim.Key, dim.Got, dim.Max)
			}
		}
	}
}

func TestDimsAlwaysSixWithFullMarks(t *testing.T) {
	rev := Review("你是编辑。请把 {{文本}} 改写成 3 条要点，用 JSON 输出，包含字段 title 与 reason。信息不足时直接说明。")
	if len(rev.Dims) != 6 {
		t.Fatalf("应有 6 个维度，得到 %d", len(rev.Dims))
	}
	total := 0
	wantKeys := []string{dimTask, dimOutput, dimConstraint, dimContext, dimPrecision, dimStructure}
	for i, dim := range rev.Dims {
		if dim.Key != wantKeys[i] {
			t.Errorf("第 %d 个维度应为 %s，得到 %s", i, wantKeys[i], dim.Key)
		}
		if dim.Got < 0 || dim.Got > dim.Max {
			t.Errorf("维度 %s 越界: %d/%d", dim.Key, dim.Got, dim.Max)
		}
		total += dim.Max
	}
	if total != 100 {
		t.Errorf("六维满分应为 100，得到 %d", total)
	}
}

// 代码块里的内容不参与任何匹配：这是最容易出误报的地方。
func TestCodeBlockIsIgnored(t *testing.T) {
	text := "你是编辑。\n\n## 任务\n把 {{文本}} 改写成 3 条要点。\n\n## 约束\n不要编造。信息不足时直接说明。\n\n## 输出格式\n返回 JSON：\n\n```json\n{\n  \"note\": \"你好，大约 200 条\",\n  \"date\": \"2024-12-19\",\n  \"please\": \"不要解释，要非常详细\"\n}\n```\n"
	rev := Review(text)
	got := ruleSet(rev.Findings)
	for _, rule := range []string{"P01", "P02", "P03", "C03", "E04", "H03", "T04"} {
		if got[rule] > 0 {
			t.Errorf("代码块里的内容触发了 %s，这是误报", rule)
		}
	}
}

// H01 也不许动代码块：零宽字符和空行都在代码块里时，不应该报也不应该改。
func TestHygieneLeavesCodeBlockAlone(t *testing.T) {
	text := "你是编辑，请改写 {{文本}}。\n\n```text\n第一行\u200b零宽\n\n\n\n第四行之后\n　全角空格\n```\n"
	rev := Review(text)
	if n := ruleSet(rev.Findings)["H01"]; n != 0 {
		t.Errorf("代码块里的零宽字符 / 空行 / 全角空格不该报 H01，得到 %d 条", n)
	}
	out := ApplyAllFixes(text)
	if !strings.Contains(out.Text, "\u200b") || !strings.Contains(out.Text, "　") {
		t.Errorf("代码块内容被改写了:\n%s", out.Text)
	}
}

func TestHygieneFixesOutsideCodeBlock(t *testing.T) {
	text := "你是编辑，请改写\u200b {{文本}}。\n\n\n\n\n## 约束\n不要编造，信息不足时直接说明。\n\n## 输出格式\n返回 JSON，字段为 title。"
	rev := Review(text)
	got := ruleSet(rev.Findings)
	if got["H01"] == 0 {
		t.Fatalf("应报 H01，实际命中=%v", ruleNames(rev.Findings))
	}
	out := ApplyAllFixes(text)
	if strings.Contains(out.Text, "\u200b") {
		t.Errorf("零宽字符没被清掉:\n%q", out.Text)
	}
	if strings.Contains(out.Text, "\n\n\n") {
		t.Errorf("连续空行没被压掉:\n%q", out.Text)
	}
	if !strings.Contains(out.Text, "## 约束") {
		t.Errorf("正文被误删:\n%q", out.Text)
	}
}

func TestApplyAllFixesIsStable(t *testing.T) {
	text := readSample(t, "bad-02-long-prose.txt")
	first := ApplyAllFixes(text)
	if !first.Changed {
		t.Fatal("长文差样本应该至少有一处可改")
	}
	if len(first.Applied) == 0 || len(first.Applied) > maxFixRounds {
		t.Errorf("应用条数 %d 不在 (0, %d] 内", len(first.Applied), maxFixRounds)
	}
	// 再跑一遍不应再有变化（收敛）。
	second := ApplyAllFixes(first.Text)
	if second.Changed {
		t.Errorf("第二次全部采纳仍在改动: %v", second.Applied)
	}
	// 同一份输入两次结果必须一致。
	if again := ApplyAllFixes(text); again.Text != first.Text || len(again.Applied) != len(first.Applied) {
		t.Error("ApplyAllFixes 对同一输入不稳定")
	}
	if first.Review.Score <= Review(text).Score {
		t.Errorf("全部采纳后分数应上升：%d → %d", Review(text).Score, first.Review.Score)
	}
	if first.Review.Score != first.Review.Potential {
		t.Errorf("全部采纳后再无潜力可分，%d ≠ %d", first.Review.Score, first.Review.Potential)
	}
}

func TestPotentialMatchesApplyAll(t *testing.T) {
	for _, name := range []string{"bad-01-vague.txt", "bad-02-long-prose.txt", "bad-03-json-no-fields.txt", "bad-04-contradiction.txt", "bad-05-mixed-hygiene.txt"} {
		text := readSample(t, name)
		want := ApplyAllFixes(text).Review.Score
		if got := Review(text).Potential; got != want {
			t.Errorf("%s 的 Potential=%d，与全部采纳后的分数 %d 不一致", name, got, want)
		}
	}
}

func TestApplyFixSingle(t *testing.T) {
	text := "你是编辑，请把 {{文本}} 改写成要点。\n\n## 约束\n只能用给定信息。\n\n## 输出格式\n返回 JSON，字段为 title。\n"
	rev := Review(text)
	if ruleSet(rev.Findings)[ruleC01] == 0 {
		t.Fatalf("样本应命中 C01，实际=%v", ruleNames(rev.Findings))
	}
	out := ApplyFix(text, ruleC01, 0)
	if !out.Changed || len(out.Applied) != 1 || out.Applied[0] != ruleC01 {
		t.Fatalf("C01 应被应用，得到 changed=%v applied=%v", out.Changed, out.Applied)
	}
	if !strings.Contains(out.Text, "信息不足") {
		t.Errorf("C01 的改写应补上兜底句:\n%s", out.Text)
	}
	if out.Review.Findings == nil {
		t.Error("RewriteResult.Review 必须带上新文本的体检")
	}
	if out.Review.Score < rev.Score {
		t.Errorf("补兜底句后分数不应下降：%d → %d", rev.Score, out.Review.Score)
	}
}

func TestApplyFixOutOfRangeAndNoFix(t *testing.T) {
	text := readSample(t, "good-01-structured.txt")
	// 没这条规则
	if out := ApplyFix(text, "Z99", 0); out.Changed || out.Text != text {
		t.Error("未知规则应原样返回")
	}
	// occurrence 越界
	if out := ApplyFix(text, ruleT01, 5); out.Changed || out.Text != text {
		t.Error("越界的 occurrence 应原样返回")
	}
	// 有 finding 但没有 fix（T05 只提示）
	rev := Review(text)
	if ruleSet(rev.Findings)[ruleT05] == 0 {
		t.Skip("该样本没有 T05")
	}
	if out := ApplyFix(text, ruleT05, 0); out.Changed || out.Text != text {
		t.Error("没有 Fix 的 finding 应原样返回")
	}
}

// 逐条采纳直到收敛，结果应与「全部采纳」一致（同一条链）。
func TestApplyFixLoopReachesPotential(t *testing.T) {
	text := readSample(t, "bad-01-vague.txt")
	current := text
	for i := 0; i < maxFixRounds; i++ {
		rev := Review(current)
		f := firstAutoFix(rev.Findings, map[string]bool{})
		if f == nil {
			break
		}
		next := ApplyFix(current, f.Rule, f.Occurrence)
		if !next.Changed {
			t.Fatalf("%s/%d 有 Fix 却改不动", f.Rule, f.Occurrence)
		}
		current = next.Text
	}
	if got, want := Review(current).Score, Review(text).Potential; got != want {
		t.Errorf("逐条采纳到收敛应等于潜在分数：%d ≠ %d", got, want)
	}
}

func TestOccurrenceAndSpans(t *testing.T) {
	text := readSample(t, "bad-05-mixed-hygiene.txt")
	rev := Review(text)
	seen := map[string]int{}
	for _, f := range rev.Findings {
		want := seen[f.Rule]
		if f.Occurrence != want {
			t.Errorf("%s 的第 %d 条 finding occurrence=%d", f.Rule, want, f.Occurrence)
		}
		seen[f.Rule] = want + 1
		if f.SpanStart < 0 {
			if f.SpanEnd != -1 || f.Quote != "" {
				t.Errorf("%s 没有位置时不该带 spanEnd/quote", f.Rule)
			}
			continue
		}
		if f.SpanStart >= f.SpanEnd || f.SpanEnd > len(text) {
			t.Errorf("%s 的 span [%d,%d] 非法", f.Rule, f.SpanStart, f.SpanEnd)
			continue
		}
		if !utf8.ValidString(text[f.SpanStart:f.SpanEnd]) {
			t.Errorf("%s 的 span 切在 UTF-8 字符中间", f.Rule)
		}
	}
}

func TestFindingsSortedBySeverity(t *testing.T) {
	rev := Review(readSample(t, "bad-02-long-prose.txt"))
	rank := map[string]int{sevError: 0, sevWarn: 1, sevInfo: 2}
	last := -1
	for _, f := range rev.Findings {
		if rank[f.Severity] < last {
			t.Errorf("findings 未按 error→warn→info 排序，%s 出现在 %d 之后", f.Severity, last)
		}
		last = rank[f.Severity]
	}
}

func TestStatsAndVars(t *testing.T) {
	text := readSample(t, "good-01-structured.txt")
	rev := Review(text)
	if rev.Stats.Chars != utf8.RuneCountInString(text) {
		t.Errorf("chars=%d，实际 %d", rev.Stats.Chars, utf8.RuneCountInString(text))
	}
	if !rev.Stats.HasHeading || !rev.Stats.HasList {
		t.Errorf("结构化样本应有标题和列表：%+v", rev.Stats)
	}
	if rev.Stats.EstTokens <= 0 {
		t.Errorf("估算 token 应为正数，得到 %d", rev.Stats.EstTokens)
	}
	want := []string{"{{产品特性}}", "{{目标客户}}"}
	if len(rev.Vars) != len(want) {
		t.Fatalf("占位符应为 %v，得到 %v", want, rev.Vars)
	}
	for i, v := range want {
		if rev.Vars[i] != v {
			t.Errorf("第 %d 个占位符应为 %s，得到 %s", i, v, rev.Vars[i])
		}
	}
}

// 中英混合 / 含代码块 / 超长文本都不能 panic，分数可复现。
func TestPathologicalInputsDoNotPanic(t *testing.T) {
	cases := map[string]string{
		"50 字":   "帮我写一段 50 字左右的产品介绍，面向企业客户，语气专业，最后给出 3 个标题候选。",
		"600 字":  strings.Repeat("这是一段没有任何结构的说明文字，用来测试长度阈值。", 30),
		"2000 字": strings.Repeat("# 标题\n\n- 条目：请把内容写清楚，不要编造。\n\n", 60),
		"中英混合":   "Please 帮我 review 这份 PR,要点如下: 1) 是否有潜在 bug? 2) 命名是否清晰. 谢谢!",
		"含代码块":   "你是工程师。\n\n```go\nfunc main() { fmt.Println(\"hi\") }\n```\n\n## 任务\n解释上面这段代码。",
		"未闭合围栏":  "你是工程师。请解释下面的代码：\n\n```go\nfunc main() {}\n",
		"只有围栏":   "```\n```",
		"全是符号":   "！！？。，；：、（）【】《》",
		"只有空白":   "     \t\t  ",
		"极长单词":   strings.Repeat("supercalifragilistic", 200),
		"连续换行":   "你是编辑。\n\n\n\n\n\n\n请改写 {{文本}}。",
		"CRLF":   "你是编辑。\r\n\r\n## 任务\r\n请改写 {{文本}}。\r\n\r\n## 输出格式\r\n返回 JSON。\r\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			first := Review(text)
			second := Review(text)
			if first.Score != second.Score || first.Potential != second.Potential {
				t.Errorf("同一输入两次评审结果不一致: %d/%d vs %d/%d", first.Score, first.Potential, second.Score, second.Potential)
			}
			if first.Score < 0 || first.Score > 100 {
				t.Errorf("分数越界: %d", first.Score)
			}
			for _, dim := range first.Dims {
				if dim.Got < 0 || dim.Got > dim.Max {
					t.Errorf("维度越界: %+v", dim)
				}
			}
			for _, f := range first.Findings {
				if f.SpanStart < 0 {
					continue
				}
				if f.SpanStart >= f.SpanEnd || f.SpanEnd > len(text) {
					t.Errorf("%s 的 span [%d,%d] 越界（文本 %d 字节）", f.Rule, f.SpanStart, f.SpanEnd, len(text))
				}
			}
			out := ApplyAllFixes(text)
			if out.Review.Score < 0 || out.Review.Score > 100 {
				t.Errorf("改写后分数越界: %d", out.Review.Score)
			}
		})
	}
}

func TestC03ContradictionPairs(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"简洁↔详细", "你是编辑。请把 {{文本}} 改写成说明，要求简洁，同时要非常详细。"},
		{"只输出 JSON↔用表格", "你是编辑。请把 {{文本}} 整理一下，只输出 JSON，同时用表格再列一遍。"},
		{"不要解释↔说明理由", "你是编辑。请改写 {{文本}}，不要解释结论，同时说明理由。"},
		{"用中文↔用英文", "你是编辑。请总结 {{文本}}，用中文输出，同时用英文再写一遍。"},
		{"两个字数上限", "你是编辑。请总结 {{文本}}，不超过 200 字，另外整体控制在 500 字以内。"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rev := Review(tc.text)
			if ruleSet(rev.Findings)[ruleC03] == 0 {
				t.Errorf("应报 C03，实际命中=%v", ruleNames(rev.Findings))
			}
			if rev.Level != "A" && rev.Score >= 85 {
				t.Errorf("C03 是拦路级，分数不该还有 %d", rev.Score)
			}
		})
	}

	// 只出现一侧不算矛盾。
	for _, text := range []string{
		"你是编辑。请把 {{文本}} 改写成 3 条要点，要求简洁，每条不超过 25 字。输出 JSON，字段 title/reason。",
		"你是编辑。请把 {{文本}} 写成详细说明，用中文输出，不超过 200 字。输出 JSON，字段 title。",
	} {
		if rev := Review(text); ruleSet(rev.Findings)[ruleC03] > 0 {
			t.Errorf("没有成对矛盾却报了 C03: %q", text)
		}
	}
}

func TestT04JSONWithoutFields(t *testing.T) {
	if rulesOf("你是分析师。请把 {{数据}} 的结果用 JSON 返回。")[ruleT04] == 0 {
		t.Error("要求 JSON 但没给字段 / 示例，应报 T04")
	}
	for _, text := range []string{
		"你是分析师。请把 {{数据}} 的结果用 JSON 返回，字段为 id/title。",
		"你是分析师。请把 {{数据}} 的结果用 JSON 返回，例如 [{\"id\":1}]。",
		"你是分析师。请把 {{数据}} 的结果用 JSON 返回：\n\n```json\n{\"id\": 1}\n```\n",
	} {
		if rulesOf(text)[ruleT04] > 0 {
			t.Errorf("已给字段或示例却报 T04: %q", text)
		}
	}
}

func TestLongTextWithoutStructure(t *testing.T) {
	text := strings.Repeat("这是一段没有任何结构的说明文字。", 60)
	rev := Review(text)
	if ruleSet(rev.Findings)[ruleT02] == 0 {
		t.Errorf("超过 600 字且无标题无列表应报 T02，实际=%v", ruleNames(rev.Findings))
	}
	structured := "# 说明\n\n" + strings.Repeat("- 这是一段说明文字。\n", 60)
	if rulesOf(structured)[ruleT02] > 0 {
		t.Error("有标题和列表的长文不该报 T02")
	}
}

func TestC02OnlyNegatives(t *testing.T) {
	text := "不要写得太长，不要用术语，也不要列举案例。"
	if rulesOf(text)[ruleC02] == 0 {
		t.Errorf("只有「不要 X」没有正面要求，应报 C02，实际=%v", ruleNames(Review(text).Findings))
	}
	positive := "不要写得太长，每条控制在 20 字以内，输出 3 条要点。"
	if n := rulesOf(positive)[ruleC02]; n > 0 {
		t.Errorf("有正面要求却报了 C02（%d 条）", n)
	}
}

func TestE02ClassificationNeedsExample(t *testing.T) {
	text := "把 {{评论}} 里的问题分类成「发货」「质量」「客服」三类。"
	if rulesOf(text)[ruleE02] == 0 {
		t.Errorf("分类任务没给示例，应报 E02，实际=%v", ruleNames(Review(text).Findings))
	}
	withExample := "把 {{评论}} 里的问题分类成「发货」「质量」「客服」三类，例如「包装破了」归到「质量」。"
	if n := rulesOf(withExample)[ruleE02]; n > 0 {
		t.Errorf("给了示例却报 E02（%d 条）", n)
	}
}

func TestP05OpeningPronoun(t *testing.T) {
	text := "它应该包含三条要点，每条不超过 20 字。把 {{文本}} 改写成要点列表。"
	rev := Review(text)
	if ruleSet(rev.Findings)[ruleP05] == 0 {
		t.Errorf("开头就指代不清应报 P05，实际=%v", ruleNames(rev.Findings))
	}
	fine := "你是编辑。请把 {{文本}} 改写成 3 条要点，每条不超过 20 字。"
	if n := rulesOf(fine)[ruleP05]; n > 0 {
		t.Errorf("有角色设定却报 P05（%d 条）", n)
	}
}

func TestP04DuplicateSentences(t *testing.T) {
	text := "你是编辑。请把 {{文本}} 改写成 3 条要点。请把 {{文本}} 改写成 3 条要点。\n\n每条不超过 20 字。"
	rev := Review(text)
	if ruleSet(rev.Findings)[ruleP04] == 0 {
		t.Fatalf("重复句应报 P04，实际=%v", ruleNames(rev.Findings))
	}
	out := ApplyAllFixes(text)
	if strings.Count(out.Text, "改写成 3 条要点") != 1 {
		t.Errorf("重复句应被删掉一句:\n%s", out.Text)
	}
}

func TestPromptLabRewritesKeepPlaceholders(t *testing.T) {
	text := "你好，请帮我写一段介绍，尽量简洁，务必不要编造，谢谢你！\n\n上面是 {{产品名}} 的说明。"
	out := ApplyAllFixes(text)
	if !strings.Contains(out.Text, "{{产品名}}") {
		t.Errorf("改写弄丢了 {{占位符}}:\n%s", out.Text)
	}
	// P01 模糊词只提示不改，安全清理不该动它；客套与空强调词必须清掉。
	for _, word := range []string{"你好", "请帮我", "务必", "谢谢你"} {
		if strings.Contains(out.Text, word) {
			t.Errorf("安全清理后还留着 %q:\n%s", word, out.Text)
		}
	}
	if !strings.Contains(out.Text, "尽量") {
		t.Errorf("模糊词不该被自动删除:\n%s", out.Text)
	}
	// 删完不能留残句：开头就是正文，末尾是「。」不是「。！」。
	if !strings.HasPrefix(out.Text, "写一段介绍") {
		t.Errorf("删客套后开头应直接是正文:\n%s", out.Text)
	}
	if strings.Contains(out.Text, "。！") || strings.HasPrefix(out.Text, "，") {
		t.Errorf("删客套后留下了孤立标点:\n%s", out.Text)
	}
}

// 混进实词里的字不能被当成空强调词删掉。
func TestEmphasisWordsDoNotEatRealWords(t *testing.T) {
	text := "请分析这组数据：非常规样本、特别行政区客户、绝对值、千万级记录都算进去。"
	out := ApplyAllFixes(text).Text
	for _, keep := range []string{"非常规样本", "特别行政区", "绝对值", "千万级记录"} {
		if !strings.Contains(out, keep) {
			t.Errorf("实词 %q 被误删了:\n%s", keep, out)
		}
	}
}

// 中文为主的提示词，补出来的兜底句和占位小节必须是中文；英文的用英文。
func TestInsertedCopyFollowsTextLanguage(t *testing.T) {
	zh := ApplyAllFixes("介绍一下我们的 AI 课程，要吸引人。").Text
	if !strings.Contains(zh, "信息不足时直接说明") || !strings.Contains(zh, "## 输入") {
		t.Errorf("中文提示词应补中文占位:\n%s", zh)
	}
	if strings.Contains(zh, "If information is missing") || strings.Contains(zh, "## Input") {
		t.Errorf("中文提示词里混进了英文占位:\n%s", zh)
	}
	en := ApplyAllFixes("Introduce our AI course in one short paragraph.").Text
	if !strings.Contains(en, "If information is missing") || !strings.Contains(en, "## Input") {
		t.Errorf("英文提示词应补英文占位:\n%s", en)
	}
}

// e04Fix 取第 occurrence 条 E04 finding。
func e04Fix(t *testing.T, rev ReviewResult, occurrence int) Finding {
	t.Helper()
	for _, f := range rev.Findings {
		if f.Rule == ruleE04 && f.Occurrence == occurrence {
			return f
		}
	}
	t.Fatalf("没有 E04/%d：%v", occurrence, ruleNames(rev.Findings))
	return Finding{}
}

// E04 的 fix 把写死的字面量换成 {{占位名}}，同一字面量的每一处一起换。
func TestE04FixParameterizesEveryOccurrence(t *testing.T) {
	text := "上线时间 2024-12-19，写的时候注意别和其他活动撞车，另外 2024-12-19 这个日期也要写进去。"
	rev := Review(text)
	f := e04Fix(t, rev, 0)
	if f.Fix == nil || f.Fix.Kind != "replace" || !f.Fix.Auto {
		t.Fatalf("E04 应带一个可一键采纳的 replace fix，得到 %+v", f.Fix)
	}
	if len(f.Fix.edits) != 2 {
		t.Errorf("同一字面量出现两处，应有两个 edit，得到 %d 个", len(f.Fix.edits))
	}
	out := ApplyFix(text, ruleE04, 0)
	if !out.Changed || !strings.Contains(out.Text, "上线时间 {{日期}}") || !strings.Contains(out.Text, "另外 {{日期}} 这个日期") {
		t.Errorf("两处都应换成 {{日期}}:\n%s", out.Text)
	}
	if strings.Contains(out.Text, "2024-12-19") {
		t.Errorf("字面量没换干净:\n%s", out.Text)
	}
	// 换完这条 finding 就该消失，而且不能冒出新的 error。
	if ruleSet(out.Review.Findings)[ruleE04] > 0 {
		t.Errorf("参数化后仍在报 E04，实际=%v", ruleNames(out.Review.Findings))
	}
	for _, nf := range out.Review.Findings {
		if nf.Severity == sevError {
			t.Errorf("参数化后冒出了 error：%s", nf.Rule)
		}
	}
	// 新占位符要出现在 vars 里，前端才能提示「这里现在是变量」。
	if !strings.Contains(strings.Join(out.Review.Vars, " "), "{{日期}}") {
		t.Errorf("vars 里应有 {{日期}}，得到 %v", out.Review.Vars)
	}
}

// 同一类字面量的第 2、3… 个（不同的）加序号：日期 / 日期2 / 日期3。
func TestE04PlaceholderNamesNumberByIdKind(t *testing.T) {
	text := "上线时间 2024-12-19，上次发布是 2023-01-05，另外卖了 128 单。"
	rev := Review(text)
	if len(rev.Findings) < 3 {
		t.Fatalf("应该有三条 finding，得到 %v", ruleNames(rev.Findings))
	}
	first := ApplyFix(text, ruleE04, 0).Text
	if !strings.Contains(first, "上线时间 {{日期}}") {
		t.Errorf("第一个日期应为 {{日期}}:\n%s", first)
	}
	second := ApplyFix(text, ruleE04, 1).Text
	if !strings.Contains(second, "上次发布是 {{日期2}}") {
		t.Errorf("第二个不同日期应为 {{日期2}}:\n%s", second)
	}
	third := ApplyFix(text, ruleE04, 2).Text
	if !strings.Contains(third, "卖了 {{数字}} 单") {
		t.Errorf("长数字应为 {{数字}}:\n%s", third)
	}
}

// 引号里的实体用 {{名称}}；文中已经有同名占位符时顺延。
func TestE04PlaceholderNameSkipsExistingVars(t *testing.T) {
	text := "产品叫\"智写\"，不要提到\"竞品A\"，体例照 {{名称}} 来。"
	rev := Review(text)
	if len(rev.Findings) < 2 {
		t.Fatalf("应命中两处引号实体与一处占位符，得到 %v", ruleNames(rev.Findings))
	}
	first := ApplyFix(text, ruleE04, 0).Text
	if !strings.Contains(first, "产品叫{{名称2}}") {
		t.Errorf("文中已有 {{名称}}，第一个实体应顺延到 {{名称2}}:\n%s", first)
	}
	second := ApplyFix(text, ruleE04, 1).Text
	if !strings.Contains(second, "不要提到{{名称3}}") {
		t.Errorf("第二个实体应为 {{名称3}}:\n%s", second)
	}
	if !strings.Contains(second, "{{名称}} 来") {
		t.Errorf("原有占位符不该被改:\n%s", second)
	}
}

// 代码块、{{}} 里、以及「30 字以内」这类数量都不该被参数化。
func TestE04FixLeavesCodeAndQuantitiesAlone(t *testing.T) {
	text := "把 {{2024-12-19}} 原样保留，每条不超过 30 字。\n\n```json\n{\"at\": \"2024-12-19\", \"n\": 12345}\n```\n"
	out := ApplyAllFixes(text)
	if !strings.Contains(out.Text, "{{2024-12-19}}") {
		t.Errorf("占位符里的日期不该被改:\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "不超过 30 字") {
		t.Errorf("约束里的数量不该被参数化:\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "\"at\": \"2024-12-19\"") || !strings.Contains(out.Text, "\"n\": 12345") {
		t.Errorf("代码块里的字面量不该被改:\n%s", out.Text)
	}
}
