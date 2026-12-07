package vault

import (
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestDefaultPromptRootRoundTrip(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	if got := svc.DefaultPromptRoot(); got != paths.Prompts {
		t.Fatalf("DefaultPromptRoot = %q, want %q", got, paths.Prompts)
	}

	// 「恢复默认」就是把默认绝对路径写回配置；保存后应原样读回。
	if _, err := svc.SaveConfig(ipc.AppConfigDTO{PromptRoot: svc.DefaultPromptRoot()}); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetConfig().PromptRoot; got != paths.Prompts {
		t.Fatalf("saved prompt root = %q, want %q", got, paths.Prompts)
	}
}
