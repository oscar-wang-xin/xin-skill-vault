package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// newInboxService 建一个独立的库 + 收件箱环境。
func newInboxService(t *testing.T) (*Service, string) {
	t.Helper()
	home := t.TempDir()
	svc := NewService()
	if err := svc.startupAt(appdir.At(home)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.ServiceShutdown() })
	return svc, home
}

// writeInboxFile 往收件箱写一个提示词文件（自动建分类目录）。
func writeInboxFile(t *testing.T, inbox, category, name, content string) string {
	t.Helper()
	dir := inbox
	if category != "" {
		dir = filepath.Join(inbox, category)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// 收件箱里的提示词能导进库，且源文件被搬到 .imported/。
func TestImportPromptInboxMovesFilesAfterImport(t *testing.T) {
	svc, _ := newInboxService(t)
	inbox := svc.PromptInboxDir()
	src := writeInboxFile(t, inbox, "写作", "cover.md",
		"---\ntitle: 封面文案\ncategory: 写作\ntags:\n  - 文案\n---\n\n正文一\n")

	res, err := svc.ImportPromptInbox()
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 1 {
		t.Fatalf("imported = %d, want 1 (failed=%v)", res.Imported, res.Failed)
	}

	// 源文件应当已不在原位。
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source still at %s", src)
	}
	// 归档目录里应当有一份。
	if _, err := os.Stat(filepath.Join(inbox, promptInboxArchiveDir)); err != nil {
		t.Fatalf("archive dir missing: %v", err)
	}
	// 库里应能查到这条。
	prompts, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range prompts {
		if p.Title == "封面文案" && p.Category == "写作" {
			found = true
			if p.Body != "正文一" {
				t.Fatalf("body = %q", p.Body)
			}
		}
	}
	if !found {
		t.Fatalf("prompt not in library: %+v", prompts)
	}
}

// 同一份内容再写一次：导入被判为跳过，且文件照样搬走（否则会永远堵在收件箱）。
func TestImportPromptInboxSkipsDuplicateButStillArchives(t *testing.T) {
	svc, _ := newInboxService(t)
	inbox := svc.PromptInboxDir()
	content := "---\ntitle: 去重\ncategory: 测试\nversion: 1\n---\n\n同一份内容\n"

	writeInboxFile(t, inbox, "测试", "dup-v1.md", content)
	if _, err := svc.ImportPromptInbox(); err != nil {
		t.Fatal(err)
	}

	// 再放一份一模一样的。
	second := writeInboxFile(t, inbox, "测试", "dup-v1.md", content)
	res, err := svc.ImportPromptInbox()
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 0 || res.Skipped != 1 {
		t.Fatalf("imported=%d skipped=%d, want 0/1", res.Imported, res.Skipped)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Fatalf("duplicate file left in inbox: %s", second)
	}
}

// frontmatter 坏掉的文件导不进去，也必须留在原地——用户要能看到是哪一份。
//
// 注意：未闭合的 `---` 不算坏文件，那种情况被当作「没有 frontmatter」的普通正文
// 处理（标题取文件名），是有意的宽容。真正的坏文件是 YAML 本身不合法。
func TestImportPromptInboxKeepsBrokenFile(t *testing.T) {
	svc, _ := newInboxService(t)
	inbox := svc.PromptInboxDir()
	// 引号没闭合：yaml.Unmarshal 会报错。
	broken := writeInboxFile(t, inbox, "", "broken.md", "---\ntitle: \"未闭合\ncategory: 测试\n---\n\n正文\n")

	res, err := svc.ImportPromptInbox()
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 0 {
		t.Fatalf("imported = %d, want 0", res.Imported)
	}
	if len(res.Failed) != 1 {
		t.Fatalf("failed = %v, want 1 entry", res.Failed)
	}
	if _, err := os.Stat(broken); err != nil {
		t.Fatalf("broken file should stay in inbox: %v", err)
	}
}

// 空收件箱 / 不存在的收件箱都给出明确错误，不是静默成功。
func TestImportPromptInboxReportsEmptyInbox(t *testing.T) {
	svc, _ := newInboxService(t)

	if _, err := svc.ImportPromptInbox(); err == nil {
		t.Fatal("expected error for missing inbox")
	}

	if err := os.MkdirAll(svc.PromptInboxDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ImportPromptInbox(); err == nil {
		t.Fatal("expected error for empty inbox")
	}
}

// 归档区里的文件不会被再次统计、也不会被再次导入。
func TestImportPromptInboxIgnoresArchive(t *testing.T) {
	svc, _ := newInboxService(t)
	inbox := svc.PromptInboxDir()
	writeInboxFile(t, inbox, "测试", "once.md", "---\ntitle: 一次性\ncategory: 测试\n---\n\n正文\n")
	if _, err := svc.ImportPromptInbox(); err != nil {
		t.Fatal(err)
	}

	status, err := svc.GetPromptInboxStatus()
	if err != nil {
		t.Fatal(err)
	}
	if status.Count != 0 {
		t.Fatalf("count = %d, want 0 (archive must not be counted)", status.Count)
	}
}

// 状态接口在收件箱不存在时也返回，不报错。
func TestGetPromptInboxStatusMissingDir(t *testing.T) {
	svc, _ := newInboxService(t)
	status, err := svc.GetPromptInboxStatus()
	if err != nil {
		t.Fatal(err)
	}
	if status.Exists || status.Count != 0 {
		t.Fatalf("status = %+v, want not exists", status)
	}
	if status.Dir == "" {
		t.Fatal("dir should be reported even when missing")
	}
}

// 配套技能能装进技能库，重复调用是幂等的，且不会覆盖用户改过的版本。
func TestInstallPromptInboxSkill(t *testing.T) {
	svc, _ := newInboxService(t)

	status, err := svc.GetPromptInboxSkillStatus()
	if err != nil {
		t.Fatal(err)
	}
	if status.Installed {
		t.Fatal("should not be installed on a fresh library")
	}

	installed, err := svc.InstallPromptInboxSkill()
	if err != nil {
		t.Fatal(err)
	}
	if !installed.Installed {
		t.Fatal("install did not report installed")
	}
	skillFile := filepath.Join(svc.paths.Skills, builtinSkillSlug, "SKILL.md")
	if _, err := os.Stat(skillFile); err != nil {
		t.Fatalf("SKILL.md missing: %v", err)
	}

	// 装完能被技能库扫到（slug / name / 描述都对），用户在技能库页面看得见。
	skills, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, s := range skills {
		if s.Slug == builtinSkillSlug {
			found = true
			if s.Name == "" || s.Description == "" {
				t.Fatalf("scanned skill missing metadata: %+v", s)
			}
		}
	}
	if !found {
		t.Fatalf("installed skill not visible via ListSkills: %+v", skills)
	}

	// 用户改过之后，再调一次不能盖回去。
	const edited = "---\nname: xin-prompt-inbox\ndescription: 用户改过\n---\n\n自定义\n"
	if err := os.WriteFile(skillFile, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InstallPromptInboxSkill(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(skillFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != edited {
		t.Fatal("re-install overwrote the user's edited SKILL.md")
	}
}

// 技能被禁用（在 .disabled 下）也算已安装，不该再提示安装。
func TestPromptInboxSkillStatusCountsDisabledAsInstalled(t *testing.T) {
	svc, _ := newInboxService(t)
	disabled := filepath.Join(svc.paths.DisabledSkills, builtinSkillSlug)
	if err := os.MkdirAll(disabled, 0o700); err != nil {
		t.Fatal(err)
	}
	status, err := svc.GetPromptInboxSkillStatus()
	if err != nil {
		t.Fatal(err)
	}
	if !status.Installed {
		t.Fatal("disabled skill should count as installed")
	}
}

// 内置技能内容必须是可解析的 SKILL.md（name 与目录名一致）。
func TestBuiltinPromptInboxSkillIsValid(t *testing.T) {
	if len(builtinPromptInboxSkill) == 0 {
		t.Fatal("embedded skill is empty")
	}
	meta, err := fsx.ParseFrontmatter(builtinPromptInboxSkill)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if meta.Name != builtinSkillSlug {
		t.Fatalf("name = %q, want %q", meta.Name, builtinSkillSlug)
	}
	if meta.Description == "" {
		t.Fatal("description is required for a skill")
	}
}

// 直接放在收件箱根目录、又没写 category 的文件，分类必须是「未分类」，
// 不能是目录名 prompts-inbox —— 那是文件夹，不是分类。
func TestImportPromptInboxRootFileGetsUncategorized(t *testing.T) {
	svc, _ := newInboxService(t)
	inbox := svc.PromptInboxDir()
	writeInboxFile(t, inbox, "", "root.md", "---\ntitle: 根目录条目\n---\n\n正文\n")

	if _, err := svc.ImportPromptInbox(); err != nil {
		t.Fatal(err)
	}
	prompts, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range prompts {
		if p.Title == "根目录条目" {
			if p.Category != uncategorizedPromptCategory {
				t.Fatalf("category = %q, want %q", p.Category, uncategorizedPromptCategory)
			}
			return
		}
	}
	t.Fatalf("prompt not imported: %+v", prompts)
}

// 放在分类子目录里的文件，分类照旧取目录名。
func TestImportPromptInboxSubdirKeepsFolderCategory(t *testing.T) {
	svc, _ := newInboxService(t)
	inbox := svc.PromptInboxDir()
	writeInboxFile(t, inbox, "研发", "sub.md", "---\ntitle: 子目录条目\n---\n\n正文\n")

	if _, err := svc.ImportPromptInbox(); err != nil {
		t.Fatal(err)
	}
	prompts, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range prompts {
		if p.Title == "子目录条目" {
			if p.Category != "研发" {
				t.Fatalf("category = %q, want 研发", p.Category)
			}
			return
		}
	}
	t.Fatalf("prompt not imported: %+v", prompts)
}

// frontmatter 显式写了 category 的，即使放在根目录也要用它。
func TestImportPromptInboxDeclaredCategoryWins(t *testing.T) {
	svc, _ := newInboxService(t)
	inbox := svc.PromptInboxDir()
	writeInboxFile(t, inbox, "", "declared.md", "---\ntitle: 声明分类\ncategory: 办公\n---\n\n正文\n")

	if _, err := svc.ImportPromptInbox(); err != nil {
		t.Fatal(err)
	}
	prompts, err := svc.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range prompts {
		if p.Title == "声明分类" {
			if p.Category != "办公" {
				t.Fatalf("category = %q, want 办公", p.Category)
			}
			return
		}
	}
	t.Fatalf("prompt not imported: %+v", prompts)
}

// 收件箱路径固定在 <home>/.xin/prompts-inbox。
func TestPromptInboxDirLayout(t *testing.T) {
	svc, home := newInboxService(t)
	want := filepath.Join(home, ".xin", "prompts-inbox")
	if got := svc.PromptInboxDir(); got != want {
		t.Fatalf("inbox dir = %q, want %q", got, want)
	}
}

// 确保 ImportPromptInbox 的类型确实是 ipc.ImportPromptsResult（绑定面不漂）。
var _ = func() ipc.ImportPromptsResult {
	return ipc.ImportPromptsResult{}
}
