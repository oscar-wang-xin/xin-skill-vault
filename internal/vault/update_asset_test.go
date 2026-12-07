package vault

import (
	"strings"
	"testing"
)

type testAsset = struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

func asset(name string) testAsset {
	return testAsset{Name: name, BrowserDownloadURL: "https://example.test/" + name, Size: 1}
}

// 发布页同时挂着两个包，文件名只差 machine/user。
// 不按安装范围区分，就会永远选中 api 返回顺序里的第一个。
func TestChooseReleaseAssetPrefersScope(t *testing.T) {
	// api 顺序里 system 在前，故意让 user 排在后面
	assets := []testAsset{
		asset("xinskillvault-0.3.1-system-setup.exe"),
		asset("xinskillvault-0.3.1-user-setup.exe"),
	}

	scope := installScope()
	_, name, _ := chooseReleaseAsset(assets)

	want := "xinskillvault-0.3.1-" + scope + "-setup.exe"
	if name != want {
		t.Fatalf("选中 %q，期望 %q（当前范围 %s）", name, want, scope)
	}
}

// 只有单一包时不该因为范围加分而选空。
func TestChooseReleaseAssetFallsBackWhenScopeMissing(t *testing.T) {
	cases := [][]testAsset{
		{asset("xinskillvault-0.3.1-setup.exe")},
		{asset("xinskillvault-0.3.1-system-setup.exe")},
		{asset("xinskillvault-0.3.1-user-setup.exe")},
	}
	for _, assets := range cases {
		_, name, _ := chooseReleaseAsset(assets)
		if name != assets[0].Name {
			t.Fatalf("单包场景选中 %q，期望 %q", name, assets[0].Name)
		}
	}
}

// msi 也能用，且同样尊重范围。
func TestChooseReleaseAssetAcceptsMSI(t *testing.T) {
	assets := []testAsset{
		asset("app-system-setup.msi"),
		asset("app-user-setup.msi"),
	}
	_, name, _ := chooseReleaseAsset(assets)
	if !strings.HasSuffix(name, ".msi") {
		t.Fatalf("应选中 msi，得到 %q", name)
	}
	if !strings.Contains(name, installScope()) {
		t.Fatalf("msi 包名 %q 未匹配范围 %s", name, installScope())
	}
}

// 非安装包一律跳过。
func TestChooseReleaseAssetRejectsNonPackages(t *testing.T) {
	assets := []testAsset{
		asset("SHA256SUMS.txt"),
		asset("source.tar.gz"),
	}
	if _, name, _ := chooseReleaseAsset(assets); name != "" {
		t.Fatalf("不该选中任何文件，得到 %q", name)
	}
}
