package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestSkillGroupCRUD(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	skillDir := filepath.Join(paths.Skills, "demo")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: demo\ndescription: demo skill\n---\n\n# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	skills, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: 10})
	if err != nil || len(skills) == 0 {
		t.Fatalf("skills = %+v, err = %v", skills, err)
	}
	group, err := svc.CreateSkillGroup(ipc.SkillGroupRequest{Name: "测试组合", Desc: "说明", Tags: []string{"设计", "前端"}, Skills: []string{skills[0].ID}})
	if err != nil {
		t.Fatal(err)
	}
	if group.ID == "" || len(group.Skills) != 1 || len(group.Tags) != 2 {
		t.Fatalf("created group = %+v", group)
	}
	list, err := svc.ListSkillGroups()
	if err != nil || len(list) != 1 || len(list[0].Skills) != 1 || len(list[0].Tags) != 2 {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if _, err := svc.CreateSkillGroup(ipc.SkillGroupRequest{Name: "测试组合"}); err == nil {
		t.Fatal("expected duplicate group name to fail")
	}
	updated, err := svc.UpdateSkillGroup(ipc.SkillGroupRequest{ID: group.ID, Name: "改名组合", Desc: "新说明", Tags: []string{"写作"}, Skills: []string{}})
	if err != nil || updated.Name != "改名组合" || len(updated.Skills) != 0 || len(updated.Tags) != 1 || updated.Tags[0] != "写作" {
		t.Fatalf("updated = %+v, err = %v", updated, err)
	}
	if err := svc.DeleteSkillGroup(group.ID); err != nil {
		t.Fatal(err)
	}
	list, err = svc.ListSkillGroups()
	if err != nil || len(list) != 0 {
		t.Fatalf("after delete = %+v, err = %v", list, err)
	}
}
