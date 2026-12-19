package promptlab

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// polishSample 是最小可用的样本：一句话里带模糊词（P01 有定位区间），
// 其余部分都合规，所以「只改这一句」的提分能一眼看出来。
const polishSample = "你是产品经理，帮我把 {{素材}} 写成一段产品介绍，尽量简洁。\n\n" +
	"## 要求\n- 不要使用感叹号\n\n" +
	"## 输出格式\n返回 JSON，字段 title 与 body。\n\n" +
	"信息不足时直接说明，不要编造。\n"

// 模型改好的那一句：模糊词换成可量化的要求。
const polishGoodSentence = "你是产品经理，帮我把 {{素材}} 写成一段产品介绍，不超过 60 字。"

// 片段是「整句」，不是光秃秃的 span。
func TestPolishTargetTakesWholeSentence(t *testing.T) {
	target, ok := PolishTargetFor(polishSample, ruleP01, 0)
	if !ok {
		t.Fatal("P01 有定位区间，应该取得到片段")
	}
	want := "你是产品经理，帮我把 {{素材}} 写成一段产品介绍，尽量简洁。"
	if target.Snippet != want {
		t.Errorf("片段应是整句：\n got: %q\nwant: %q", target.Snippet, want)
	}
	if target.Rule != ruleP01 || target.Occurrence != 0 {
		t.Errorf("rule / occurrence 不对: %s / %d", target.Rule, target.Occurrence)
	}
	if utf8.RuneCountInString(target.Snippet) <= utf8.RuneCountInString("尽量") {
		t.Error("片段不能只是一个词")
	}

	if target.System != polishSystemPrompt {
		t.Errorf("system prompt 不对: %q", target.System)
	}
	for _, part := range []string{
		target.Hint,
		"硬性要求：只输出修改后的片段",
		"保留所有 {{占位符}} 与 ```代码块```",
		"【原文片段】",
		target.Snippet,
	} {
		if part == "" || !strings.Contains(target.User, part) {
			t.Errorf("user prompt 里缺少 %q:\n%s", part, target.User)
		}
	}
	if strings.Contains(target.Snippet, "## 要求") {
		t.Error("片段只应到句末标点为止，不能越到下一段")
	}
}

// 没有定位区间的规则（缺输出格式 / 缺兜底说明…）不能「按句子改」。
func TestPolishTargetNeedsLocatableSpan(t *testing.T) {
	text := "你好，请帮我写一段产品介绍，尽量简洁。\n"
	for _, rule := range []string{ruleT03, ruleC01, ruleE01, ruleT05} {
		if _, ok := PolishTargetFor(text, rule, 0); ok {
			t.Errorf("%s 没有 span，不该给得出片段", rule)
		}
	}
	// 同一条文本里，有 span 的规则照样能取到。
	for _, rule := range []string{ruleP01, ruleP03} {
		if _, ok := PolishTargetFor(text, rule, 0); !ok {
			t.Errorf("%s 有 span，应该取得到片段", rule)
		}
	}
	// 找不到这条 finding 也一样。
	if _, ok := PolishTargetFor(text, ruleP01, 9); ok {
		t.Error("越界的 occurrence 不该给得出片段")
	}
}

// 整句超过 800 字就不送模型（前端本不该给按钮，硬调也只是拿到拒绝）。
func TestPolishTargetRejectsLongSentence(t *testing.T) {
	long := "请把 {{素材}} 改写成一段产品介绍，" + strings.Repeat("说明产品特点", 200) + "，尽量简洁。"
	if _, ok := PolishTargetFor(long, ruleP01, 0); ok {
		t.Fatal("超过 800 字的整句不该返回片段")
	}
	v := PolishVerdictFor(long, ruleP01, 0, "短一点。")
	if v.Accepted || v.Reason != polishReasonTooLong {
		t.Errorf("应以 too_long 拒绝: %+v", v)
	}
	if v.Text != long {
		t.Error("拒绝时 Text 必须是原文")
	}
}

// 改对了就采纳：分数至少 +2。
func TestPolishVerdictAccepts(t *testing.T) {
	v := PolishVerdictFor(polishSample, ruleP01, 0, polishGoodSentence)
	if !v.Accepted || v.Reason != polishReasonOK {
		t.Fatalf("应该采纳: %+v", v)
	}
	if v.After < v.Before+2 {
		t.Errorf("采纳要求分数至少 +2：%d → %d", v.Before, v.After)
	}
	if !strings.Contains(v.Text, "不超过 60 字") {
		t.Errorf("新文本应含模型改好的那一句:\n%s", v.Text)
	}
	if strings.Contains(v.Text, "尽量") {
		t.Errorf("模糊词应被改掉:\n%s", v.Text)
	}
	if !strings.Contains(v.Text, "{{素材}}") || !strings.Contains(v.Text, "## 输出格式") {
		t.Error("句外的内容必须原样保留")
	}
	if got := Review(v.Text).Score; got != v.After {
		t.Errorf("After 应与新文本的体检分数一致：%d ≠ %d", v.After, got)
	}
}

// 整段被 ``` 围栏包着就剥掉围栏（带语言标记也一样），剩下的正常走闸门。
func TestPolishVerdictStripsCodeFence(t *testing.T) {
	for _, reply := range []string{
		"```\n" + polishGoodSentence + "\n```",
		"```text\n" + polishGoodSentence + "\n```",
		"```markdown\n" + polishGoodSentence + "\n```",
	} {
		v := PolishVerdictFor(polishSample, ruleP01, 0, reply)
		if !v.Accepted {
			t.Fatalf("剥掉围栏后应该采纳（reply=%q）: %+v", reply, v)
		}
		if strings.Contains(v.Text, "```") || strings.Contains(v.Text, "```text") {
			t.Errorf("围栏应被剥掉:\n%s", v.Text)
		}
		if !strings.Contains(v.Text, "不超过 60 字") {
			t.Errorf("正文应保留:\n%s", v.Text)
		}
	}
}

// cleanPolishReply 的几种形状。
func TestCleanPolishReply(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"  改好了。  ", "改好了。"},
		{"```\n改好了。\n```", "改好了。"},
		{"```text\n改好了。\n```", "改好了。"},
		{"```改好了。```", "改好了。"},
		// 第一行不是纯语言标记（「text 改好了。」）时不敢当围栏信息剥，宁可保留。
		{"```text 改好了。\n```", "text 改好了。"},
		{"   ", ""},
		{"```\n```", ""},
		// 只有「整段被围栏包着」才剥；只是正文里带代码块的不动。
		{"```\n代码块\n```\n后面还有一句。", "```\n代码块\n```\n后面还有一句。"},
	}
	for _, c := range cases {
		if got := cleanPolishReply(c.in); got != c.want {
			t.Errorf("cleanPolishReply(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// 闸门：四种拒绝各有各的理由，且都保留原文。
func TestPolishVerdictRejects(t *testing.T) {
	cases := []struct {
		name   string
		reply  string
		reason string
	}{
		{"空回复", "   \n", polishReasonEmptyReply},
		{"只有围栏", "```\n\n```", polishReasonEmptyReply},
		{"丢了占位符", "你是产品经理，帮我把素材写成一段产品介绍，不超过 60 字。", polishReasonVarsLost},
		{"多出矛盾约束", "你是产品经理，帮我把 {{素材}} 写成一段产品介绍，不超过 60 字，也不要超过 200 字。", polishReasonNewError},
		{"分数没涨", "你是产品经理，帮我把 {{素材}} 写成一段产品介绍，大概 60 字。", polishReasonNoGain},
	}
	before := Review(polishSample).Score
	for _, c := range cases {
		v := PolishVerdictFor(polishSample, ruleP01, 0, c.reply)
		if v.Accepted {
			t.Errorf("%s：不该采纳，实得 %+v", c.name, v)
			continue
		}
		if v.Reason != c.reason {
			t.Errorf("%s：reason = %q, want %q", c.name, v.Reason, c.reason)
		}
		if v.Text != polishSample {
			t.Errorf("%s：拒绝时必须原样返回原文", c.name)
		}
		if v.Before != before {
			t.Errorf("%s：Before 应为原文分数 %d，实得 %d", c.name, before, v.Before)
		}
	}
}

// 写作「原样返回」那种（模型把片段抄回来）要落到 no_gain；单独再钉一次更清楚。
func TestPolishVerdictIdenticalReplyIsNoGain(t *testing.T) {
	v := PolishVerdictFor(polishSample, ruleP01, 0, "你是产品经理，帮我把 {{素材}} 写成一段产品介绍，尽量简洁。")
	if v.Accepted || v.Reason != polishReasonNoGain {
		t.Errorf("原样抄回来应是 no_gain: %+v", v)
	}
	if v.After != v.Before {
		t.Errorf("没改动时 After 应等于 Before：%d ≠ %d", v.After, v.Before)
	}
}

// 没有可定位片段时（前端本不该调）也要给个明确的结论，而不是静默采纳。
func TestPolishVerdictWithoutTarget(t *testing.T) {
	text := "你好，请帮我写一段产品介绍，尽量简洁。\n"
	v := PolishVerdictFor(text, ruleT03, 0, "随便改改。")
	if v.Accepted || v.Reason != polishReasonNoTarget {
		t.Errorf("没有定位区间的规则应以 no_target 拒绝: %+v", v)
	}
	if v.Text != text {
		t.Error("拒绝时 Text 必须是原文")
	}
}
