package vault

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"xinskillvault/internal/ipc"
	"xinskillvault/internal/localllm"
	"xinskillvault/internal/promptlab"
)

// 本地小模型（L2）的入口：探测、按诊断单改一句、连通性测试。
//
// 三条边界落在这一层：
//   - 只连 127.0.0.1（internal/localllm 里把死），提示词不出本机；
//   - 改完必须过闸门才采纳（promptlab.PolishVerdictFor），不通过就退回原文；
//   - 模型不可用不报错、不影响 L0 结果：探测失败只是 Available=false。

const (
	// localModelDetectTimeout 是探测的总超时（单个运行时各自 300ms）。
	localModelDetectTimeout = 2 * time.Second
	// localModelChatTimeout 是单条 finding 的一次改写上限（设计稿 §5.2：30 秒）。
	localModelChatTimeout = 30 * time.Second
	// localModelTestTimeout 是「测试」按钮的上限，比改写短。
	localModelTestTimeout = 15 * time.Second
	// localModelTestRunes 是测试回复回显的字数上限。
	localModelTestRunes = 120
)

// 连通性测试用的最短对话：只验证「能连上、能回话」。
const (
	localModelTestSystem = "你是测试助手。"
	localModelTestUser   = "请只回复：OK"
)

// LocalModelStatus 探测本机的模型运行时（Ollama / llama.cpp / LM Studio）。
//
// 永远返回非 nil 的 Providers：界面直接判 available / length，不用处理 null。
func (s *Service) LocalModelStatus() ipc.LocalModelStatusDTO {
	ctx, cancel := context.WithTimeout(context.Background(), localModelDetectTimeout)
	defer cancel()

	found := localllm.Detect(ctx)
	providers := make([]ipc.LocalModelDTO, 0, len(found))
	available := false
	for _, p := range found {
		models := p.Models
		if models == nil {
			models = []string{}
		}
		if len(models) > 0 {
			available = true
		}
		providers = append(providers, ipc.LocalModelDTO{
			ID:      p.ID,
			Name:    p.Name,
			BaseURL: p.BaseURL,
			Models:  models,
		})
	}
	return ipc.LocalModelStatusDTO{Available: available, Providers: providers}
}

// PolishPromptFinding 让本地模型按一条 finding 改它所在的那一句。
//
// 全流程：定位整句 → 调模型 → 清理回复 → 套回原文 → 校验 → 重新体检 → 过闸门。
// 闸门不过返回 Accepted=false 的结论（不报错）：那是「模型改得不够好」，不是故障。
func (s *Service) PolishPromptFinding(text, rule string, occurrence int, providerID, model string) (ipc.PromptLabPolishDTO, error) {
	target, ok := promptlab.PolishTargetFor(text, rule, occurrence)
	if !ok {
		// 没有定位区间（或整句超过 800 字）的 finding 不能「按句子改」。
		return ipc.PromptLabPolishDTO{}, ipc.NewError(ipc.CodeInvalidArg, "这条问题没有可改的原文片段")
	}

	provider, model, err := localModelChoice(providerID, model)
	if err != nil {
		return ipc.PromptLabPolishDTO{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), localModelChatTimeout)
	defer cancel()
	reply, err := localllm.Chat(ctx, provider, model, target.System, target.User)
	if err != nil {
		return ipc.PromptLabPolishDTO{}, ipc.Wrap(ipc.CodeIO, "本地模型调用失败", err)
	}

	v := promptlab.PolishVerdictFor(text, rule, occurrence, reply)
	return ipc.PromptLabPolishDTO{
		Text:     v.Text,
		Review:   promptlab.Review(v.Text),
		Accepted: v.Accepted,
		Reason:   v.Reason,
		Before:   v.Before,
		After:    v.After,
		Model:    model,
	}, nil
}

// TestLocalModel 用一条极短的对话验证能不能连上、能不能回话。
//
// 返回 trim 后的回复（最多 120 字）；连不上 / 没模型都按 ipc 错误返回，
// 让设置页直接用 serviceErrorText 显示。
func (s *Service) TestLocalModel(providerID, model string) (string, error) {
	provider, model, err := localModelChoice(providerID, model)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), localModelTestTimeout)
	defer cancel()
	reply, err := localllm.Chat(ctx, provider, model, localModelTestSystem, localModelTestUser)
	if err != nil {
		return "", ipc.Wrap(ipc.CodeIO, "本地模型调用失败", err)
	}
	return truncateRunes(strings.TrimSpace(reply), localModelTestRunes), nil
}

// localModelChoice 在刚探测到的运行时里挑「用哪个 provider 的哪个模型」。
//
// 规则：
//   - 给了 providerID 就按 ID 找，找不到说明它掉线了；
//   - 给了 model 就在该 provider 的模型列表里确认，找不到同样算掉线；
//   - 都没给就用第一个 provider 的第一个模型。
func localModelChoice(providerID, model string) (localllm.Provider, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), localModelDetectTimeout)
	defer cancel()

	list := localllm.Detect(ctx)
	if len(list) == 0 {
		return localllm.Provider{}, "", ipc.NewError(ipc.CodeNotReady, "未检测到本地模型（Ollama / llama.cpp / LM Studio）")
	}

	providerID = strings.TrimSpace(providerID)
	model = strings.TrimSpace(model)

	provider, found := pickProvider(list, providerID, model)
	if !found {
		return localllm.Provider{}, "", ipc.NewError(ipc.CodeNotReady, "本地模型不在线，请重新检测")
	}
	if model == "" {
		if len(provider.Models) == 0 {
			return localllm.Provider{}, "", ipc.NewError(ipc.CodeNotReady, "本地模型不在线，请重新检测")
		}
		model = provider.Models[0]
	} else if !hasModel(provider.Models, model) {
		return localllm.Provider{}, "", ipc.NewError(ipc.CodeNotReady, "本地模型不在线，请重新检测")
	}
	return provider, model, nil
}

// pickProvider 按 ID 挑 provider；没给 ID 时优先挑「带这个模型」的那个，否则第一个。
func pickProvider(list []localllm.Provider, providerID, model string) (localllm.Provider, bool) {
	if providerID != "" {
		for _, p := range list {
			if p.ID == providerID {
				return p, true
			}
		}
		return localllm.Provider{}, false
	}
	if model != "" {
		for _, p := range list {
			if hasModel(p.Models, model) {
				return p, true
			}
		}
	}
	return list[0], true
}

// hasModel 判断模型是否在列表里。
func hasModel(models []string, model string) bool {
	for _, m := range models {
		if m == model {
			return true
		}
	}
	return false
}

// truncateRunes 按字数截断（不给回复长度做保证，只求提示框别撑爆）。
func truncateRunes(text string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit]) + "…"
}
