package vault

import (
	"strings"
	"testing"

	"xinskillvault/internal/ipc"
)

// 入参校验是这条链路最该守住的一关：下游要下载、解压并写盘。
func TestInstallSkillsShRejectsBadInput(t *testing.T) {
	svc, _ := newInstallService(t)

	cases := []struct {
		name    string
		source  string
		skillID string
	}{
		{"empty source", "", "demo"},
		{"source without slash", "vercel-labs", "demo"},
		{"source with spaces", "vercel labs/skills", "demo"},
		{"source with url", "https://github.com/a/b", "demo"},
		{"empty skill id", "owner/repo", ""},
		{"skill id with slash", "owner/repo", "a/b"},
		{"skill id with backslash", "owner/repo", `a\b`},
		{"skill id with traversal", "owner/repo", ".."},
	}
	for _, tc := range cases {
		_, err := svc.InstallSkillsSh(ipc.SkillsShInstallRequest{
			Source: tc.source, SkillID: tc.skillID,
		})
		if err == nil {
			t.Fatalf("%s: expected an error, got nil", tc.name)
		}
		appErr, ok := err.(*ipc.AppError)
		if !ok {
			t.Fatalf("%s: expected AppError, got %T", tc.name, err)
		}
		if appErr.Code != ipc.CodeInvalidArg {
			t.Fatalf("%s: code = %q, want %q", tc.name, appErr.Code, ipc.CodeInvalidArg)
		}
	}
}

// 仓库地址必须匹配 owner/repo，且只允许安全字符。
func TestSkillsShRepoPattern(t *testing.T) {
	ok := []string{"vercel-labs/skills", "a/b", "owner/repo.name", "o-w_n/r-s_n"}
	bad := []string{"", "one", "a/b/c", "a b/c", "a/b c", "../x", "a/../b", "https://a/b", "a/b?x=1"}

	for _, v := range ok {
		if !skillsShRepoPattern.MatchString(v) {
			t.Fatalf("expected %q to match", v)
		}
	}
	for _, v := range bad {
		if skillsShRepoPattern.MatchString(v) {
			t.Fatalf("expected %q to be rejected", v)
		}
	}
}

// 技能目录名不能带分隔符，否则会写到仓库根之外。
func TestInstallSkillsShRejectsPathSeparators(t *testing.T) {
	svc, _ := newInstallService(t)

	for _, id := range []string{"a/b", `a\b`, "../evil", "..", "."} {
		_, err := svc.InstallSkillsSh(ipc.SkillsShInstallRequest{
			Source: "owner/repo", SkillID: id,
		})
		if err == nil {
			t.Fatalf("skill id %q should be rejected", id)
		}
		if !strings.Contains(err.Error(), "不合法") {
			t.Fatalf("skill id %q: unexpected error %v", id, err)
		}
	}
}

// codeload 归档的顶层包装目录要按仓库名 + 分支推导，不能猜。
func TestZipWrapperNameMatchesCodeloadLayout(t *testing.T) {
	cases := []struct{ repo, branch, want string }{
		{"vercel-labs/skills", "main", "skills-main"},
		{"owner/repo", "master", "repo-master"},
	}
	for _, tc := range cases {
		if got := zipWrapperName(tc.repo, tc.branch); got != tc.want {
			t.Fatalf("zipWrapperName(%q,%q) = %q, want %q", tc.repo, tc.branch, got, tc.want)
		}
	}
}

// 仓库路径推导只剥掉真实存在的包装层。
func TestRepoRelativePathKeepsRealDirs(t *testing.T) {
	root := "/tmp/repo"
	if got := repoRelativePath(root, root+"/skills-main/skills/browser", "skills-main"); got != "skills/browser" {
		t.Fatalf("got %q", got)
	}
	// 第一层不是包装层时保持原样
	if got := repoRelativePath(root, root+"/skills/browser", "other-main"); got != "skills/browser" {
		t.Fatalf("got %q", got)
	}
}
