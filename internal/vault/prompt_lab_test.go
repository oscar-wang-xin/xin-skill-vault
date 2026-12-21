package vault

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/market"
	"xinskillvault/internal/promptlab"
)

// 列表徽章的分数必须和 Prompt Lab 的体检结果一致，改正文后要跟着变。
func TestPromptLabScoresFollowPrompts(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	body := "介绍一下我们的产品，要吸引人，谢谢！"
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "产品介绍", Category: "未分类", Body: body})
	if err != nil {
		t.Fatal(err)
	}

	scores, err := svc.ListPromptScores()
	if err != nil || len(scores) != 1 || scores[0].ID != created.ID {
		t.Fatalf("scores = %+v, err = %v", scores, err)
	}
	want := promptlab.Review(body)
	if scores[0].Score != want.Score || scores[0].Level != want.Level {
		t.Errorf("徽章 %d/%s 与体检 %d/%s 不一致", scores[0].Score, scores[0].Level, want.Score, want.Level)
	}

	// 改成一段体检结论不同的正文：缓存按正文哈希，不能拿旧分数糊弄。
	next := "你是产品经理，请把 {{素材}} 改写成一封邮件。\n\n## 要求\n- 不要使用感叹号\n\n## 输出格式\n返回 JSON，字段 title 与 body。\n\n信息不足时直接说明，不要编造。\n"
	if nextScore := promptlab.Review(next).Score; nextScore == want.Score {
		t.Fatalf("测试样本的两段正文分数相同（%d），无法验证重算", nextScore)
	}
	if _, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "产品介绍", Category: "未分类", Body: next, NewVersion: true,
	}); err != nil {
		t.Fatal(err)
	}

	scores, err = svc.ListPromptScores()
	if err != nil || len(scores) != 1 {
		t.Fatalf("scores after update = %+v, err = %v", scores, err)
	}
	if after := promptlab.Review(next); scores[0].Score != after.Score || scores[0].Level != after.Level {
		t.Errorf("改正文后分数应重算：%d/%s ≠ %d/%s",
			scores[0].Score, scores[0].Level, after.Score, after.Level)
	}
}

func TestPromptScoreCacheKeysOnBody(t *testing.T) {
	body := "帮我把 {{素材}} 改写成 3 条要点，每条不超过 20 字。"
	first := promptScoreOf(body)
	if again := promptScoreOf(body); again != first {
		t.Errorf("同一段正文两次结果应一致：%+v ≠ %+v", first, again)
	}
	rev := promptlab.Review(body)
	if first.score != rev.Score || first.level != rev.Level {
		t.Errorf("缓存结果 %+v 与体检 %d/%s 不一致", first, rev.Score, rev.Level)
	}
	if other := promptScoreOf("另起一段完全不同的正文。"); other == first {
		t.Errorf("不同正文不该共用同一个缓存结果：%+v", other)
	}
}

func TestPromptScoreCacheCapsEntries(t *testing.T) {
	reset := func() {
		promptScoreCache.mu.Lock()
		promptScoreCache.items = map[string]promptScore{}
		promptScoreCache.order = nil
		promptScoreCache.mu.Unlock()
	}
	reset()
	t.Cleanup(reset)

	for i := 0; i < promptScoreCacheLimit+3; i++ {
		promptScoreCache.store(fmt.Sprintf("key-%d", i), promptScore{score: i})
	}

	promptScoreCache.mu.Lock()
	defer promptScoreCache.mu.Unlock()
	if got := len(promptScoreCache.items); got != promptScoreCacheLimit {
		t.Fatalf("cache size = %d, want %d", got, promptScoreCacheLimit)
	}
	if got := len(promptScoreCache.order); got != promptScoreCacheLimit {
		t.Fatalf("cache order size = %d, want %d", got, promptScoreCacheLimit)
	}
	if _, ok := promptScoreCache.items["key-0"]; ok {
		t.Errorf("oldest key was not evicted")
	}
	if _, ok := promptScoreCache.items[fmt.Sprintf("key-%d", promptScoreCacheLimit+2)]; !ok {
		t.Errorf("newest key is missing")
	}
}

func TestApplyPromptTemplateViaService(t *testing.T) {
	svc := NewService()
	out := svc.ApplyPromptTemplate("帮我写一篇产品说明，不要使用感叹号。")
	if !out.Changed {
		t.Fatal("没有分节的提示词应该被重排")
	}
	if !strings.Contains(out.Text, "## 任务\n帮我写一篇产品说明，不要使用感叹号。\n") {
		t.Errorf("任务句应进任务小节：\n%s", out.Text)
	}
	if out.Review.Score != promptlab.Review(out.Text).Score {
		t.Errorf("Review 应是对新文本的体检：%d ≠ %d", out.Review.Score, promptlab.Review(out.Text).Score)
	}
}

// 「可借鉴」两路语料都走本地：技巧缓存 + 我的提示词库，且绝不去拉网络。
func TestSuggestPromptTipsReadsLocalCorpusOnly(t *testing.T) {
	svc, _ := newInstallService(t)

	// 语料 1：技巧清单缓存（直接写文件，模拟上次打开过技巧页）。
	cache := promptTipsCache{
		Feed: market.PromptTipFeed{Tips: []market.PromptTip{{
			ID: "p1", Title: "把输出格式写死", Category: "输出契约", Summary: "返回 JSON 与字段名",
			Content: "写清输出格式：返回 JSON，列出字段名。",
		}}},
		Source:    "http://127.0.0.1:1/prompts.json",
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := writePromptTipsCache(svc.promptTipsCachePath(), cache); err != nil {
		t.Fatal(err)
	}
	// 缓存存在也不能顺手去联网：配置一个必然打不通的地址，联网就会报错/变慢。
	svc.cfg.PromptTipsURL = "http://127.0.0.1:1/prompts.json"

	// 语料 2：我的提示词库（两条，一条讲输出格式，一条与输出格式无关）。
	mine, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "我的输出格式模板", Category: "未分类", Body: "写清输出格式：返回 JSON，列出字段名。\n第二行不该进摘要。",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "周末菜谱", Category: "生活", Body: "把冰箱里的食材做成一桌晚饭。",
	}); err != nil {
		t.Fatal(err)
	}

	// 只触发 T03（缺输出格式）的文本 → 主题 output。
	text := "你是资深编辑，请把 {{素材}} 整理成一封给客户的邮件。信息不足时直接说明，不要编造。"
	got := svc.SuggestPromptTips(text, "")
	if got == nil {
		t.Fatal("返回空时也要是空切片，不能是 nil")
	}
	if len(got) == 0 {
		t.Fatal("应该有可借鉴的条目")
	}
	sources := map[string]bool{}
	for _, s := range got {
		sources[s.Source] = true
		if s.Topic != "output" {
			t.Errorf("这条文本的主题应是 output：%+v", s)
		}
		if s.Source == "library" && s.ID == "prompt:"+mine.ID && strings.Contains(s.Summary, "\n") {
			t.Errorf("摘要要去掉换行：%q", s.Summary)
		}
	}
	if !sources["tip"] || !sources["library"] {
		t.Errorf("两路语料都该出现，实际 %v（%+v）", sources, got)
	}

	// 正在体检的那条自己不算「可借鉴」。
	for _, s := range svc.SuggestPromptTips(text, mine.ID) {
		if s.ID == "prompt:"+mine.ID {
			t.Errorf("excludePromptID 没生效：%+v", s)
		}
	}

	// 体检干净（没有 findings）→ 空切片，不是 nil。
	cleanText := "你是资深编辑，请把 {{素材}} 整理成 3 条要点，输出 JSON，字段 title 与 body。\n\n## 要求\n- 不要编造\n\n信息不足时直接说明。\n"
	if findings := promptlab.Review(cleanText).Findings; len(findings) != 0 {
		t.Fatalf("这段文本应当体检干净，实际有 %d 条 findings", len(findings))
	}
	clean := svc.SuggestPromptTips(cleanText, "")
	if clean == nil {
		t.Fatal("没有 findings 时应返回空切片而不是 nil")
	}
	if len(clean) != 0 {
		t.Errorf("体检干净就不该有推荐，实际 %+v", clean)
	}
}

// 语料没变（同一 key）就复用同一个索引；key 变了就重建。
func TestSuggestionSearcherCacheKeyedByKey(t *testing.T) {
	first := []promptlab.SuggestionDoc{{ID: "a", Source: "tip", Title: "t", Summary: "s", Body: "输出 JSON", Category: "c"}}
	if cachedSuggestionSearcher("k1", first) != cachedSuggestionSearcher("k1", first) {
		t.Error("同一份语料应复用索引")
	}
	second := []promptlab.SuggestionDoc{{ID: "a", Source: "tip", Title: "t", Summary: "s", Body: "输出表格", Category: "c"}}
	if cachedSuggestionSearcher("k1", first) == cachedSuggestionSearcher("k2", second) {
		t.Error("key 变了应重建索引")
	}
}

// Prompt Lab 每敲一次字都会请求「可借鉴」：语料必须按库版本号复用，
// 不能每次都去 ListPrompts（全盘扫描 + 索引同步）。
func TestSuggestPromptTipsCachesLibraryCorpus(t *testing.T) {
	svc, _ := newInstallService(t)
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "我的输出格式模板", Category: "未分类", Body: "写清输出格式：返回 JSON，列出字段名。",
	})
	if err != nil {
		t.Fatal(err)
	}
	text := "你是资深编辑，请把 {{素材}} 整理成一封给客户的邮件。信息不足时直接说明，不要编造。"

	first := svc.SuggestPromptTips(text, "")
	libraryHit := false
	for _, item := range first {
		if item.ID == "prompt:"+created.ID {
			libraryHit = true
		}
	}
	if !libraryHit {
		t.Fatalf("语料里应有刚建的提示词：%+v", first)
	}

	// 绕过 Service 把文件删掉：版本号没变，所以这次必须还拿缓存里的语料。
	if err := os.Remove(created.FilePath); err != nil {
		t.Fatal(err)
	}
	second := svc.SuggestPromptTips(text, "")
	if len(second) != len(first) {
		t.Fatalf("语料没变时不该重新读盘：%d → %d", len(first), len(second))
	}

	// 版本号变了（写操作 / 一次成功的磁盘同步）就必须重新读盘。
	svc.bumpPromptLibrary()
	third := svc.SuggestPromptTips(text, "")
	for _, item := range third {
		if item.ID == "prompt:"+created.ID {
			t.Fatalf("语料已失效，不该再有已删除的提示词：%+v", item)
		}
	}
}
