package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
)

// DetectAgents 的 Installed/Residual 必须与 GetAgentCatalog 使用同一判定，
// 避免启动期 os.Stat 刷新把「残留目录」覆盖成「已安装」。
func TestDetectAgentsInstalledAndResidual(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	// 卸载后只剩空技能目录 + logs：目录存在，但工具本体不在。
	residual := filepath.Join(home, ".demo-residual", "skills")
	if err := os.MkdirAll(filepath.Join(home, ".demo-residual", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(residual, 0o755); err != nil {
		t.Fatal(err)
	}

	// 已安装工具、还没分发任何技能：技能目录为空，但配置根有自身配置。
	installed := filepath.Join(home, ".demo-installed", "skills")
	if err := os.MkdirAll(installed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".demo-installed", "settings.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	statuses := svc.DetectAgents([]string{filepath.Join(home, ".demo-residual", "skills"), installed})
	if len(statuses) != 2 {
		t.Fatalf("expected 2 statuses, got %d", len(statuses))
	}
	if !statuses[0].Exists || statuses[0].Installed || !statuses[0].Residual {
		t.Fatalf("residual case wrong: %+v", statuses[0])
	}
	if !statuses[1].Exists || !statuses[1].Installed || statuses[1].Residual {
		t.Fatalf("installed-without-skills case wrong: %+v", statuses[1])
	}
}
