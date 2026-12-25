package vault

import (
	"os"
	"path/filepath"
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

// 整仓安装的技能（slug 是仓库名、SKILL.md 的 name 对不上）：
// 更新时带仓库路径就按路径定位，不再按名字猜目录。
func TestLocateSkillsShDirUsesRecordedPath(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "raw-style-main")
	writeRepoFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeRepoFile("SKILL.md", "---\nname: raw-style-prompter\n---\n")
	writeRepoFile("skills/raw-style-prompter/SKILL.md", "---\nname: raw-skill\n---\n")

	cases := []struct {
		name      string
		skillPath string
		pathGiven bool
		want      string
		wantErr   bool
	}{
		// 带路径、空串 = 仓库根：直接取仓库根，不看 SKILL.md 的 name
		{"recorded root", "", true, repo, false},
		// 带路径、子目录：直接取子目录
		{"recorded subdir", "skills/raw-style-prompter", true, filepath.Join(repo, "skills", "raw-style-prompter"), false},
		// 带路径但目录不存在：报错，不静默回退
		{"recorded path missing", "skills/gone", true, "", true},
		// 没带路径：按 skillID 找不到目录时，退回仓库根（整仓技能）
		{"no path falls back to root", "", false, repo, false},
	}
	for _, tc := range cases {
		got, err := locateSkillsShDir(root, "owner/raw-style", "main", tc.skillPath, tc.pathGiven, "raw-style")
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%s: expected error, got %q", tc.name, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// 没带路径、skillID 能对上目录名时仍按旧逻辑找。
func TestLocateSkillsShDirByName(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "skills-main", "skills", "find-skills")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: find-skills\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := locateSkillsShDir(root, "owner/skills", "main", "", false, "find-skills")
	if err != nil || got != dir {
		t.Fatalf("got %q, err %v; want %q", got, err, dir)
	}
}

// 仓库路径不许跳出仓库。
func TestNormalizeRepoPathRejectsTraversal(t *testing.T) {
	ok := map[string]string{"": "", ".": "", "/": "", "skills/foo": "skills/foo", "skills/foo/": "skills/foo", `skills\foo`: "skills/foo"}
	for in, want := range ok {
		got, err := normalizeRepoPath(in)
		if err != nil || got != want {
			t.Fatalf("normalizeRepoPath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"..", "../x", "skills/../../x", "skills/..", "/../x"} {
		if _, err := normalizeRepoPath(bad); err == nil {
			t.Fatalf("normalizeRepoPath(%q): expected error", bad)
		}
	}
}
