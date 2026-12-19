package promptlab

import (
	"strings"
	"testing"
)

// 模板重排只搬原句：原文里的每一句都得在新文本里原样找得到。
// 角色句会在逗号处拆成两段（角色 + 后半句），所以找不到整句时按逗号逐段比对。
func assertUnitsPreserved(t *testing.T, before, after string) {
	t.Helper()
	for _, para := range strings.Split(strings.ReplaceAll(before, "\r\n", "\n"), "\n\n") {
		for _, sentence := range splitSentences(para) {
			plain := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(sentence), "-*+ "))
			if plain == "" {
				continue
			}
			if strings.Contains(after, plain) {
				continue
			}
			pieces := strings.FieldsFunc(plain, func(r rune) bool { return r == '，' || r == ',' })
			ok := len(pieces) > 1
			from := 0
			for _, piece := range pieces {
				piece = strings.TrimSpace(piece)
				if piece == "" {
					continue
				}
				at := strings.Index(after[from:], piece)
				if at < 0 {
					ok = false
					break
				}
				from += at + len(piece)
			}
			if !ok {
				t.Errorf("原句被改写或丢失：%q\n---\n%s", plain, after)
			}
		}
	}
}

// errorRules 取一份体检里所有 error 级别的 rule 集合。
func errorRules(rev ReviewResult) map[string]bool {
	out := map[string]bool{}
	for _, f := range rev.Findings {
		if f.Severity == sevError {
			out[f.Rule] = true
		}
	}
	return out
}

func TestApplyTemplateLeavesStructuredTextAlone(t *testing.T) {
	structured := "# 任务\n\n写一段产品介绍。\n\n## 输出格式\n\n返回 JSON。\n"
	out := ApplyTemplate(structured)
	if out.Changed || out.Text != structured {
		t.Errorf("已有标题结构就不该重排：\n%s", out.Text)
	}
	if len(out.Applied) != 0 {
		t.Errorf("没改动时 Applied 应为空，得到 %v", out.Applied)
	}

	for _, blank := range []string{"", "   \n\t "} {
		if out := ApplyTemplate(blank); out.Changed || out.Text != blank {
			t.Errorf("空文本应原样返回，得到 %q", out.Text)
		}
	}
}

func TestApplyTemplateReflowsProse(t *testing.T) {
	text := "你是产品经理，帮我写一篇新版本发布的产品说明。\n\n" +
		"不要使用感叹号，语气必须专业，控制在 300 字以内。\n\n" +
		"上线前请自查一遍。\n"
	out := ApplyTemplate(text)
	if !out.Changed {
		t.Fatal("没有分节的提示词应该被重排")
	}
	if len(out.Applied) != 1 || out.Applied[0] != "TEMPLATE" {
		t.Errorf("Applied 应为 [TEMPLATE]，得到 %v", out.Applied)
	}

	got := out.Text
	// 角色句不加标题，排在最前；「你是…，帮我…」按逗号拆成角色 + 任务。
	if !strings.HasPrefix(got, "你是产品经理\n\n## 任务\n帮我写一篇新版本发布的产品说明。\n") {
		t.Errorf("角色句与任务小节不对：\n%s", got)
	}
	if !strings.Contains(got, "## 要求\n- 不要使用感叹号，语气必须专业，控制在 300 字以内。\n") {
		t.Errorf("要求应逐条成行并补上列表符：\n%s", got)
	}
	if !strings.Contains(got, "## 补充说明\n上线前请自查一遍。\n") {
		t.Errorf("无法归类的句子应进补充说明：\n%s", got)
	}
	// 没有输入说明也没有占位符、没有输出痕迹 → 两个占位小节（与 E01 / T03 同一份文案）。
	if !strings.Contains(got, "## 输入\n"+inputPlaceholderZH) {
		t.Errorf("缺输入说明应放占位小节：\n%s", got)
	}
	if !strings.Contains(got, "## 输出格式\n"+outputPlaceholderZH) {
		t.Errorf("缺输出格式应放占位小节：\n%s", got)
	}
	if !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
		t.Errorf("结尾应恰好留一个换行：%q", got[len(got)-4:])
	}
	// 小节顺序：角色 → 任务 → 输入 → 要求 → 输出格式 → 示例 → 补充说明。
	order := []string{"你是产品经理", "## 任务", "## 输入", "## 要求", "## 输出格式", "## 补充说明"}
	last := -1
	for _, head := range order {
		at := strings.Index(got, head)
		if at < 0 {
			t.Fatalf("缺少 %q：\n%s", head, got)
		}
		if at < last {
			t.Errorf("小节顺序不对，%q 出现在前一段之前：\n%s", head, got)
		}
		last = at
	}
	assertUnitsPreserved(t, text, got)

	// 重排过再跑一次：已经有标题了，不该再动。
	if again := ApplyTemplate(got); again.Changed {
		t.Errorf("重排结果再重排仍在改动：\n%s", again.Text)
	}
}

func TestApplyTemplateKeepsCodeBlockAsExample(t *testing.T) {
	block := "```python\ndef add(a, b):\n    return a + b\n```"
	text := "请解释下面这段代码做了什么，用三句话说明白，读者是没有编程基础的同事。\n\n" + block + "\n"
	out := ApplyTemplate(text)
	if !out.Changed {
		t.Fatal("应该被重排")
	}
	if !strings.Contains(out.Text, "## 示例\n"+block) {
		t.Errorf("代码块应整体进示例小节、原样保留：\n%s", out.Text)
	}
	assertUnitsPreserved(t, text, out.Text)
}

func TestApplyTemplateSkipsInputSectionWhenVarsPresent(t *testing.T) {
	text := "请把 {{文本}} 改写成 3 条要点，每条不超过 20 字。\n"
	out := ApplyTemplate(text)
	if !out.Changed {
		t.Fatal("应该被重排")
	}
	if strings.Contains(out.Text, "## 输入") {
		t.Errorf("有 {{占位符}} 但没有输入单元时不该补输入小节：\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "{{文本}}") {
		t.Errorf("占位符被弄丢了：\n%s", out.Text)
	}
}

func TestApplyTemplatePromotesLeftoverToTask(t *testing.T) {
	// 整段没有任务动词：第一条「补充」要提上来当任务，不能留下空的任务小节。
	text := "关于这次发布的几点说明。\n\n语气要专业一些。\n"
	out := ApplyTemplate(text)
	if !out.Changed {
		t.Fatal("应该被重排")
	}
	if !strings.Contains(out.Text, "## 任务\n关于这次发布的几点说明。\n") {
		t.Errorf("第一条补充应提上来当任务：\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "## 补充说明\n语气要专业一些。\n") {
		t.Errorf("剩余补充应留在补充说明：\n%s", out.Text)
	}
}

func TestApplyTemplateKeepsListItemsAsRequirements(t *testing.T) {
	text := "- 不要编造数据\n- 必须标注来源\n"
	out := ApplyTemplate(text)
	if !out.Changed {
		t.Fatal("应该被重排")
	}
	if !strings.Contains(out.Text, "## 要求\n- 不要编造数据\n- 必须标注来源\n") {
		t.Errorf("列表项应逐条留在要求小节、保留原列表符：\n%s", out.Text)
	}
}

func TestApplyTemplateSplitsSentencesAndKeepsEachOnItsOwnLine(t *testing.T) {
	text := "帮我写一篇产品说明。读者是老用户！不要使用感叹号。\n"
	out := ApplyTemplate(text)
	if !out.Changed {
		t.Fatal("应该被重排")
	}
	if !strings.Contains(out.Text, "## 任务\n帮我写一篇产品说明。\n") {
		t.Errorf("段内句子应逐句成行：\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "## 要求\n- 不要使用感叹号。\n") {
		t.Errorf("「不要…」应进要求：\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "## 补充说明\n读者是老用户！\n") {
		t.Errorf("没有线索词的句子应进补充说明：\n%s", out.Text)
	}
	assertUnitsPreserved(t, text, out.Text)
}

func TestApplyTemplateUsesEnglishHeadingsForEnglishText(t *testing.T) {
	text := "You are a senior editor, please rewrite the release notes below for our customers.\n\n" +
		"Never invent facts. Output a JSON object with fields title and summary.\n"
	out := ApplyTemplate(text)
	if !out.Changed {
		t.Fatal("应该被重排")
	}
	for _, head := range []string{"You are a senior editor", "## Task", "## Input", "## Output format"} {
		if !strings.Contains(out.Text, head) {
			t.Errorf("英文提示词应有 %q：\n%s", head, out.Text)
		}
	}
	if strings.Contains(out.Text, "## 任务") || strings.Contains(out.Text, "【待补充") {
		t.Errorf("英文提示词里混进了中文标题或中文占位：\n%s", out.Text)
	}
}

func TestApplyTemplateReportsReview(t *testing.T) {
	out := ApplyTemplate("帮我写一段产品介绍。")
	if out.Review.Score != Review(out.Text).Score {
		t.Errorf("RewriteResult.Review 应是对新文本的体检：%d ≠ %d", out.Review.Score, Review(out.Text).Score)
	}
	if !strings.Contains(out.Text, "## 任务\n帮我写一段产品介绍。\n") {
		t.Errorf("任务句应进任务小节：\n%s", out.Text)
	}
}

// 基准样本：已经分了节的（好样本）一律原样返回；没分节的（差样本）重排后不能掉字、不能掉分。
func TestApplyTemplateOnSamples(t *testing.T) {
	for _, name := range []string{
		"good-01-structured.txt",
		"good-02-long-structured.txt",
		"good-03-codeblock.txt",
		"good-04-english.txt",
	} {
		text := readSample(t, name)
		if out := ApplyTemplate(text); out.Changed {
			t.Errorf("%s 已经有标题结构，不该重排：\n%s", name, out.Text)
		}
	}

	for _, name := range []string{"bad-01-vague.txt", "bad-02-long-prose.txt", "bad-05-mixed-hygiene.txt"} {
		text := readSample(t, name)
		out := ApplyTemplate(text)
		if !out.Changed {
			t.Fatalf("%s 没有分节，应该被重排", name)
		}
		assertUnitsPreserved(t, text, out.Text)
		before := Review(text)
		if out.Review.Score < before.Score {
			t.Errorf("%s 重排后分数反而低了：%d → %d\n%s", name, before.Score, out.Review.Score, out.Text)
		}
		// 重排只是搬句子 + 补小节，不该凭空多出拦路的 error（原文本来就有的不算）。
		had := errorRules(before)
		for _, f := range out.Review.Findings {
			if f.Severity == sevError && !had[f.Rule] {
				t.Errorf("%s 重排后冒出新的 error：%s\n%s", name, f.Rule, out.Text)
			}
		}
	}
}

// 带 {{占位符}} 的说明句（没有任务动词）应该进「输入」小节，而不是「补充说明」。
func TestApplyTemplateRoutesVarSentenceToInput(t *testing.T) {
	text := "请帮我写 3 条带货笔记的开头。产品是 {{产品名}}。\n"
	out := ApplyTemplate(text)
	if !out.Changed {
		t.Fatal("应该被重排")
	}
	if !strings.Contains(out.Text, "## 输入\n产品是 {{产品名}}。\n") {
		t.Errorf("含占位符的说明句应进输入小节：\n%s", out.Text)
	}
	if strings.Contains(out.Text, "## 补充说明") {
		t.Errorf("不该再落到补充说明：\n%s", out.Text)
	}
}

// 连「补充」都没有时，任务小节也要留占位，不能整节省掉。
func TestApplyTemplateKeepsTaskPlaceholderWhenNone(t *testing.T) {
	text := "不要超过 300 字。\n"
	out := ApplyTemplate(text)
	if !out.Changed {
		t.Fatal("应该被重排")
	}
	if !strings.Contains(out.Text, "## 任务\n【待补充：") {
		t.Errorf("没有任务句时应留任务占位：\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "## 要求\n- 不要超过 300 字。\n") {
		t.Errorf("约束句应进要求小节：\n%s", out.Text)
	}
}
