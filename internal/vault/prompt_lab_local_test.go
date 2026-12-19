package vault

import (
	"errors"
	"strings"
	"testing"

	"xinskillvault/internal/ipc"
)

// 探测结果的结构必须稳定：Providers 永远非 nil，Available 就是「有模型可用」。
//
// 这条不依赖本机装没装模型：装了要一致，没装也得是空切片而不是 null。
func TestLocalModelStatusShape(t *testing.T) {
	svc := NewService()
	status := svc.LocalModelStatus()

	if status.Providers == nil {
		t.Fatal("Providers 必须是空切片而不是 nil")
	}
	withModels := 0
	for _, p := range status.Providers {
		if p.ID == "" || p.Name == "" || !strings.HasPrefix(p.BaseURL, "http://127.0.0.1:") {
			t.Errorf("provider 字段不合法: %+v", p)
		}
		if p.Models == nil {
			t.Errorf("%s 的 Models 必须是空切片而不是 nil", p.ID)
		}
		if len(p.Models) > 0 {
			withModels++
		}
	}
	if status.Available != (withModels > 0) {
		t.Errorf("Available=%v 与带模型的 provider 数 %d 不一致", status.Available, withModels)
	}
}

// 没有定位区间的 finding 不能叫模型改：在探测之前就报参数错。
func TestPolishPromptFindingNeedsSpan(t *testing.T) {
	svc := NewService()
	_, err := svc.PolishPromptFinding("你好，请帮我写一段产品介绍，尽量简洁。\n", "T03", 0, "", "")
	if err == nil {
		t.Fatal("没有 span 的 finding 应报错")
	}
	var appErr *ipc.AppError
	if !errors.As(err, &appErr) || appErr.Code != ipc.CodeInvalidArg {
		t.Errorf("应返回 CodeInvalidArg，实得 %v", err)
	}
	if !strings.Contains(err.Error(), "没有可改的原文片段") {
		t.Errorf("错误文案应说明原因，实得 %q", err.Error())
	}
}
