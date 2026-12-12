package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
)

// writeSkill 在技能库里造一个目录与 SKILL.md。
func writeHealthSkill(t *testing.T, root, dir, body string) {
	t.Helper()
	path := filepath.Join(root, dir)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if body == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func healthFixture(t *testing.T) (*Service, string) {
	t.Helper()
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.ServiceShutdown() })
	return svc, paths.Skills
}

func TestCheckSkillsHealthFindings(t *testing.T) {
	svc, root := healthFixture(t)

	// 健康技能：只声明一个库内依赖。
	writeHealthSkill(t, root, "good", "---\nname: good\ndescription: 正常技能\nrequires: [helper]\n---\n正文\n")
	writeHealthSkill(t, root, "helper", "---\nname: helper\ndescription: 被依赖的技能\n---\n正文\n")
	// 缺 description。
	writeHealthSkill(t, root, "nodesc", "---\nname: nodesc\n---\n正文\n")
	// frontmatter 缺闭合，解析失败。
	writeHealthSkill(t, root, "badfm", "---\nname: badfm\ndescription: 没闭合\n正文\n")
	// 只有目录，没有 SKILL.md。
	writeHealthSkill(t, root, "noskill", "")
	// name 与目录名不一致。
	writeHealthSkill(t, root, "dir-name", "---\nname: other-name\ndescription: 名字不一致\n---\n正文\n")
	// 依赖不在库。
	writeHealthSkill(t, root, "needmissing", "---\nname: needmissing\ndescription: 依赖缺失\nrequires: [ghost]\n---\n正文\n")

	report, err := svc.CheckSkillsHealth()
	if err != nil {
		t.Fatal(err)
	}

	if report.Checked != 7 {
		t.Fatalf("应检查 7 个目录，得到 %d", report.Checked)
	}
	if report.Healthy {
		t.Fatal("有 error 时不应判为健康")
	}

	byKind := map[string]int{}
	slugs := map[string]bool{}
	for _, issue := range report.Issues {
		byKind[issue.Kind]++
		slugs[issue.Kind+"|"+issue.Slug] = true
	}
	if byKind["frontmatter"] != 1 {
		t.Fatalf("应有 1 条 frontmatter 错误，得到 %d", byKind["frontmatter"])
	}
	if byKind["missing-skill-md"] != 1 {
		t.Fatalf("应有 1 条缺 SKILL.md，得到 %d", byKind["missing-skill-md"])
	}
	if byKind["missing-description"] != 1 {
		t.Fatalf("应有 1 条缺 description，得到 %d", byKind["missing-description"])
	}
	if byKind["name-mismatch"] != 1 {
		t.Fatalf("应有 1 条 name 不一致，得到 %d", byKind["name-mismatch"])
	}
	if byKind["missing-dependency"] != 1 {
		t.Fatalf("应有 1 条依赖缺失，得到 %d", byKind["missing-dependency"])
	}
	if !slugs["missing-dependency|needmissing"] {
		t.Fatal("依赖缺失应挂在 needmissing 上")
	}
	if slugs["missing-dependency|good"] {
		t.Fatal("库内依赖不应报缺")
	}
	// 排序：error 在 warn 之前。
	if len(report.Issues) > 1 && severityRank(report.Issues[0].Severity) > severityRank(report.Issues[len(report.Issues)-1].Severity) {
		t.Fatal("问题应按 error → warn 排序")
	}
	if report.TookMs < 0 {
		t.Fatal("耗时应为非负")
	}
}

func TestCheckSkillsHealthIncludesDisabled(t *testing.T) {
	svc, root := healthFixture(t)
	writeHealthSkill(t, root, "live", "---\nname: live\ndescription: 启用中\n---\n正文\n")
	writeHealthSkill(t, filepath.Join(root, agentDisabledDir), "parked", "---\nname: parked\n---\n正文\n")

	report, err := svc.CheckSkillsHealth()
	if err != nil {
		t.Fatal(err)
	}
	if report.Checked != 2 {
		t.Fatalf("停用的技能也要体检，应检查 2 个，得到 %d", report.Checked)
	}
	found := false
	for _, issue := range report.Issues {
		if issue.Slug == "parked" && issue.Disabled && issue.Kind == "missing-description" {
			found = true
		}
	}
	if !found {
		t.Fatal("停用技能的问题应带 disabled 标记")
	}
}
