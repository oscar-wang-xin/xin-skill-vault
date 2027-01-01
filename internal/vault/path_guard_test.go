package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestSafeAgentRootRejectsProtectedDirectories(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	svc.paths = paths

	for _, root := range []string{paths.Home, filepath.Dir(home), paths.Skills, paths.AppDir} {
		if _, err := svc.safeAgentRoot(root); err == nil {
			t.Fatalf("expected protected path to be rejected: %s", root)
		}
	}

	custom := filepath.Join(home, "agents")
	if err := os.MkdirAll(custom, 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := svc.safeAgentRoot(custom)
	if err != nil {
		t.Fatalf("custom agent directory should be allowed: %v", err)
	}
	if !samePath(got, custom) {
		t.Fatalf("agent root = %q, want %q", got, custom)
	}
}

func TestOpenAgentDirOpensValidatedDirectory(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	svc.paths = paths

	agentDir := filepath.Join(home, "agents-open")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	original := openInFileManager
	var opened string
	openInFileManager = func(path string) error {
		opened = path
		return nil
	}
	t.Cleanup(func() { openInFileManager = original })

	if err := svc.OpenAgentDir(agentDir); err != nil {
		t.Fatalf("OpenAgentDir returned error: %v", err)
	}
	if !samePath(opened, agentDir) {
		t.Fatalf("opened = %q, want %q", opened, agentDir)
	}
}

func TestOpenAgentDirRejectsUnsafePaths(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	svc.paths = paths

	// 受保护目录与不存在的目录都在调用文件管理器之前返回，测试不会真的弹窗口。
	for _, raw := range []string{"", paths.Home, paths.Skills, filepath.Join(home, "missing-agent-dir")} {
		if err := svc.OpenAgentDir(raw); err == nil {
			t.Fatalf("expected OpenAgentDir to reject %q", raw)
		}
	}
}

func TestSafePromptRootRejectsRestoreOutsideHome(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	if samePath(home, outside) {
		t.Skip("test directories overlap")
	}
	paths := appdir.At(home)
	if _, err := safePromptRoot(paths, outside, true); err == nil {
		t.Fatal("restore prompt root outside home must be rejected")
	}
	if _, err := safePromptRoot(paths, filepath.Join(home, "Documents"), true); err == nil {
		t.Fatal("restore must not accept an arbitrary home subdirectory")
	}
	if _, err := safePromptRoot(paths, filepath.Join(paths.Prompts, "custom"), true); err != nil {
		t.Fatalf("prompt root under the default prompt directory should be allowed: %v", err)
	}
	if _, err := safePromptRoot(paths, filepath.Join(home, "prompts-custom"), false); err != nil {
		t.Fatalf("save prompt root under home should be allowed: %v", err)
	}
}

func TestConfigSnapshotIsIsolated(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	svc.paths = paths
	svc.cfg.UpdateMirrors = []string{"https://example.test/index.json"}

	snapshot := svc.configSnapshot()
	snapshot.UpdateMirrors[0] = "https://changed.test/index.json"
	if svc.configSnapshot().UpdateMirrors[0] != "https://example.test/index.json" {
		t.Fatal("config snapshot must not share the UpdateMirrors slice")
	}
}

func TestSaveConfigModuleVisibility(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	saved, err := svc.SaveConfig(ipc.AppConfigDTO{DisableRecommend: true})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.DisableRecommend || saved.DisablePromptTips {
		t.Fatalf("module flags = recommend:%v tips:%v", saved.DisableRecommend, saved.DisablePromptTips)
	}
	saved, err = svc.SaveConfig(ipc.AppConfigDTO{DisablePromptTips: true})
	if err != nil {
		t.Fatal(err)
	}
	if saved.DisableRecommend || !saved.DisablePromptTips {
		t.Fatalf("module flags = recommend:%v tips:%v", saved.DisableRecommend, saved.DisablePromptTips)
	}
}

func TestSaveConfigRejectsInsecureUpdateSources(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	cases := []ipc.AppConfigDTO{
		{UpdateMirrors: []string{"http://example.com/release"}},
		{UpdateManifests: []string{"ftp://example.com/latest.json"}},
	}
	for _, req := range cases {
		if _, err := svc.SaveConfig(req); err == nil {
			t.Fatalf("insecure update source was accepted: %+v", req)
		}
	}
}

func TestSaveConfigRejectsUnsafePromptRoot(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	_, err := svc.SaveConfig(ipc.AppConfigDTO{PromptRoot: filepath.Dir(home)})
	if err == nil {
		t.Fatal("prompt root outside the default prompt tree must be rejected")
	}
}
