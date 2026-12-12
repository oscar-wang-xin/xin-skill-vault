package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

// writeSkillWithRequires 造一个带 requires 声明、正文里也提到别的技能名的技能。
func writeSkillWithRequires(t *testing.T, dir, slug, requiresYAML string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: " + slug + "\ndescription: test skill\n" + requiresYAML +
		"---\n\n正文里提到 " + slug + " 只是为了举例，不算依赖。\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// frontmatter 里的 requires 要读进 DTO，并标出库里缺失的那些。
func TestSkillRequiresAndMissing(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	// alpha 依赖 beta（在同库）与 gamma（不在库）。
	writeSkillWithRequires(t, filepath.Join(paths.Skills, "alpha"), "alpha", "requires: [beta, gamma]\n")
	writeSkillWithRequires(t, filepath.Join(paths.Skills, "beta"), "beta", "")

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	var alpha, beta bool
	for _, item := range list {
		switch item.Slug {
		case "alpha":
			alpha = true
			if len(item.Requires) != 2 {
				t.Fatalf("requires = %v, want [beta gamma]", item.Requires)
			}
			if len(item.MissingRequires) != 1 || item.MissingRequires[0] != "gamma" {
				t.Fatalf("missing = %v, want [gamma]", item.MissingRequires)
			}
		case "beta":
			beta = true
			if len(item.Requires) != 0 {
				t.Fatalf("beta 不该有依赖：%v", item.Requires)
			}
		}
	}
	if !alpha || !beta {
		t.Fatalf("列表缺少技能：%+v", list)
	}
}
