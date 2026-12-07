package vault

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestScopeFromPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("仅 Windows 区分安装范围")
	}
	local := `C:\Users\someone\AppData\Local`

	cases := []struct {
		name string
		exe  string
		want string
	}{
		{
			name: "用户级安装",
			exe:  filepath.Join(local, "Programs", "Xin Skill Vault", "xinskillvault.exe"),
			want: scopeUser,
		},
		{
			name: "用户级安装的深层目录",
			exe:  filepath.Join(local, "Programs", "Xin Skill Vault", "bin", "xinskillvault.exe"),
			want: scopeUser,
		},
		{
			name: "机器级安装",
			exe:  `C:\Program Files\Oscar\Xin Skill Vault\xinskillvault.exe`,
			want: scopeMachine,
		},
		{
			name: "开发时直接跑 bin 目录",
			exe:  `D:\Workspace\alma\app\new-xin-skill-vault\bin\xinskillvault.exe`,
			want: scopeMachine,
		},
		{
			// 只共享前缀不算：Programs 的兄弟目录不是用户级安装
			name: "同级的 Programs2 不算用户级",
			exe:  filepath.Join(local, "Programs2", "Xin Skill Vault", "xinskillvault.exe"),
			want: scopeMachine,
		},
		{
			name: "目录层级不足",
			exe:  filepath.Join(local, "Programs"),
			want: scopeMachine,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scopeFromPath(tc.exe, local); got != tc.want {
				t.Fatalf("scope = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScopeFromPathWithoutLocalAppData(t *testing.T) {
	if got := scopeFromPath(`C:\Program Files\App\app.exe`, ""); got != scopeMachine {
		t.Fatalf("空 LOCALAPPDATA 应回退机器级，得到 %q", got)
	}
}

// 包名必须带上范围，否则更新时会拿错包。
func TestUpdateAssetName(t *testing.T) {
	name := updateAssetName("0.3.1")
	for _, want := range []string{"xinskillvault-0.3.1-", "-setup.exe"} {
		if !strings.Contains(name, want) {
			t.Fatalf("包名 %q 缺少 %q", name, want)
		}
	}
	if !strings.Contains(name, scopeUser) && !strings.Contains(name, scopeMachine) {
		t.Fatalf("包名 %q 未包含安装范围", name)
	}
}
