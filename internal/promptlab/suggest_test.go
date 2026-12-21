package promptlab

import (
	"reflect"
	"strings"
	"testing"
)

// 一份小语料：一条讲输出格式、一条讲信息不足的兜底、一条与任何主题都无关。
func testSuggestionDocs() []SuggestionDoc {
	return []SuggestionDoc{
		{
			ID:       "tip:output",
			Source:   "tip",
			Title:    "把输出格式写死",
			Summary:  "直接说清返回 JSON 与字段名",
			Body:     "在提示词里写清输出格式：返回 JSON，列出字段名，并给一个最小示例。字段说不清，模型就会自由发挥。",
			Category: "输出契约",
		},
		{
			ID:       "tip:fallback",
			Source:   "tip",
			Title:    "信息不足时怎么办",
			Summary:  "写明不要编造",
			Body:     "补一句兜底：信息不足时直接说明缺什么，不要编造、不要猜测。",
			Category: "约束与边界",
		},
		{
			ID:       "prompt:kitchen",
			Source:   "library",
			Title:    "周末菜谱",
			Summary:  "把冰箱里的食材做成一桌晚饭",
			Body:     "把冰箱里的食材做成一桌晚饭，少油少盐。",
			Category: "生活",
		},
	}
}

// 只触发 T03（缺输出格式）的文本：命中主题 output，讲输出格式的那条排第一。
func TestSuggestOutputTopic(t *testing.T) {
	text := "你是资深编辑，请把 {{素材}} 整理成一封给客户的邮件。信息不足时直接说明，不要编造。"
	if got := ruleNames(reviewCore(text).Findings); len(got) != 1 || got[0] != ruleT03 {
		t.Fatalf("测试样本应只触发 T03，实际 %v", got)
	}

	out := Suggest(text, testSuggestionDocs(), 3)
	if len(out) == 0 {
		t.Fatal("应该有命中")
	}
	if out[0].ID != "tip:output" {
		t.Errorf("第一条应是输出格式那条，实际 %s（%v）", out[0].ID, idsOf(out))
	}
	if out[0].Topic != "output" {
		t.Errorf("Topic 应为 output，实际 %q", out[0].Topic)
	}
	if out[0].Source != "tip" || out[0].Title == "" || out[0].Body == "" {
		t.Errorf("结果必须带原文，便于展开与复制：%+v", out[0])
	}
	// 无关的那条不该出现（分数为 0）。
	for _, s := range out {
		if s.ID == "prompt:kitchen" {
			t.Errorf("无关条目不该进结果：%+v", s)
		}
	}
}

// 只触发 C01（缺兜底）的文本：命中主题 fallback，讲「信息不足 不要编造」的那条排第一。
func TestSuggestFallbackTopic(t *testing.T) {
	text := "你是资深编辑，请把 {{素材}} 整理成 3 条要点，输出 JSON，字段 title 与 body。"
	if got := ruleNames(reviewCore(text).Findings); len(got) != 1 || got[0] != ruleC01 {
		t.Fatalf("测试样本应只触发 C01，实际 %v", got)
	}

	out := Suggest(text, testSuggestionDocs(), 3)
	if len(out) == 0 {
		t.Fatal("应该有命中")
	}
	if out[0].ID != "tip:fallback" {
		t.Errorf("第一条应是兜底那条，实际 %s（%v）", out[0].ID, idsOf(out))
	}
	if out[0].Topic != "fallback" {
		t.Errorf("Topic 应为 fallback，实际 %q", out[0].Topic)
	}
}

// 体检干净就没得可借鉴：直接返回空。
func TestSuggestCleanPromptIsEmpty(t *testing.T) {
	text := readSample(t, "good-01-structured.txt")
	if findings := reviewCore(text).Findings; len(findings) != 0 {
		t.Fatalf("样本应当体检干净，实际 %v", ruleNames(findings))
	}
	if out := Suggest(text, testSuggestionDocs(), 3); len(out) != 0 {
		t.Errorf("干净提示词不该有推荐，实际 %v", idsOf(out))
	}
}

// 边界：空文本 / 空语料 / limit <= 0 都安全返回空切片，不 panic、不返回 nil。
func TestSuggestEdgeCases(t *testing.T) {
	docs := testSuggestionDocs()
	text := "你是资深编辑，请把 {{素材}} 整理成一封给客户的邮件。信息不足时直接说明，不要编造。"

	cases := []struct {
		name  string
		text  string
		docs  []SuggestionDoc
		limit int
	}{
		{"空文本", "   ", docs, 3},
		{"空语料", text, nil, 3},
		{"语料是空切片", text, []SuggestionDoc{}, 3},
		{"limit 为 0", text, docs, 0},
		{"limit 为负", text, docs, -1},
		{"文档全是空的", text, []SuggestionDoc{{ID: "a"}, {ID: "b"}}, 3},
	}
	for _, c := range cases {
		out := Suggest(c.text, c.docs, c.limit)
		if out == nil {
			t.Errorf("%s：应返回空切片而不是 nil", c.name)
		}
		if len(out) != 0 {
			t.Errorf("%s：不该有结果，实际 %v", c.name, idsOf(out))
		}
	}
}

// limit 生效：语料够多时最多返回 limit 条。
func TestSuggestRespectsLimit(t *testing.T) {
	docs := []SuggestionDoc{}
	for _, name := range []string{"a", "b", "c", "d"} {
		docs = append(docs, SuggestionDoc{
			ID:     "tip:" + name,
			Source: "tip",
			Title:  "输出格式 " + name,
			Body:   "写清输出格式：返回 JSON，列字段名。",
		})
	}
	text := "你是资深编辑，请把 {{素材}} 整理成一封给客户的邮件。信息不足时直接说明，不要编造。"

	if out := Suggest(text, docs, 2); len(out) != 2 {
		t.Errorf("limit=2 应返回 2 条，实际 %d", len(out))
	}
	if out := Suggest(text, docs, 10); len(out) != 4 {
		t.Errorf("limit 超过语料量时返回全部 4 条，实际 %d", len(out))
	}
}

// 同分按 ID 升序：四条内容一样，ID 自然的字母序就是输出顺序。
func TestSuggestTieBreaksByID(t *testing.T) {
	docs := []SuggestionDoc{}
	for _, name := range []string{"c", "a", "d", "b"} {
		docs = append(docs, SuggestionDoc{
			ID:     "tip:" + name,
			Source: "tip",
			Title:  "输出格式",
			Body:   "写清输出格式：返回 JSON，列字段名。",
		})
	}
	text := "你是资深编辑，请把 {{素材}} 整理成一封给客户的邮件。信息不足时直接说明，不要编造。"

	out := Suggest(text, docs, 4)
	if got := idsOf(out); strings.Join(got, ",") != "tip:a,tip:b,tip:c,tip:d" {
		t.Errorf("同分应按 ID 升序，实际 %v", got)
	}
}

// 分词：中文按字符二元组，单字保留，拉丁按小写词；标点只是分隔符。
func TestTokenize(t *testing.T) {
	got := tokenize("输出格式 JSON！a")
	want := []string{"输出", "出格", "格式", "json", "a"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("tokenize = %v，期望 %v", got, want)
	}
	if out := tokenize("字"); len(out) != 1 || out[0] != "字" {
		t.Errorf("单字应保留：%v", out)
	}
	// 「输出格式」和「输出 格式」切出来的词不同——这就是字段之间要有分隔符的原因。
	if got := tokenize("输出\n格式"); strings.Contains(strings.Join(got, "|"), "出格") {
		t.Errorf("换行应切断二元组：%v", got)
	}
}

// H 段规则（零宽字符 / 引号 / 空行）没有可借鉴的内容，不参与检索。
func TestSuggestIgnoresHygieneTopics(t *testing.T) {
	if spec, ok := topicByRule[ruleH01]; ok {
		t.Errorf("H01 不该有主题：%+v", spec)
	}
	for _, rule := range []string{ruleH02, ruleH03} {
		if spec, ok := topicByRule[rule]; ok {
			t.Errorf("%s 不该有主题：%+v", rule, spec)
		}
	}
	topics := suggestionTopicsFor([]Finding{{Rule: ruleH01}, {Rule: ruleH02}, {Rule: ruleH03}})
	if len(topics) != 0 {
		t.Errorf("H 段规则不应产出主题，实际 %+v", topics)
	}
}

func idsOf(list []Suggestion) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, s.ID)
	}
	return out
}

// 复用的索引必须与一次性查询给出完全相同的结果；空语料 / 非法 limit 也要安全。
func TestSearcherMatchesSuggest(t *testing.T) {
	docs := testSuggestionDocs()
	searcher := NewSearcher(docs)
	for _, text := range []string{
		"写一段产品介绍，输出 JSON。",
		"信息不足时怎么办？",
		"",
	} {
		got := searcher.Search(text, 3)
		want := Suggest(text, docs, 3)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("复用索引与 Suggest 不一致：%q\n got=%+v\nwant=%+v", text, got, want)
		}
	}
	if got := searcher.Search("输出 JSON", 0); len(got) != 0 {
		t.Errorf("limit <= 0 应返回空：%+v", got)
	}
	if got := NewSearcher(nil).Search("输出 JSON", 3); len(got) != 0 {
		t.Errorf("空语料应返回空：%+v", got)
	}
	var nilSearcher *Searcher
	if got := nilSearcher.Search("输出 JSON", 3); len(got) != 0 {
		t.Errorf("nil Searcher 应安全返回空：%+v", got)
	}
}
