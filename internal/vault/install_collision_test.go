package vault

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func newInstallService(t *testing.T) (*Service, appdir.Paths) {
	t.Helper()
	svc := NewService()
	paths := appdir.At(t.TempDir())
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.ServiceShutdown() })
	return svc, paths
}

// seedLocalSkill 在库里放一个本地（非市场）技能，模拟用户自己写的那份。
func seedLocalSkill(t *testing.T, svc *Service, paths appdir.Paths, slug string) {
	t.Helper()
	dir := filepath.Join(paths.Skills, slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: " + slug + "\ndescription: hand written\n---\n\nbody\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := svc.conn.Exec(`INSERT INTO skills (id, slug, name, source, path, created_at, updated_at)
VALUES (?, ?, ?, 'manual', ?, ?, ?)`, "sk_"+slug, slug, slug, dir, now, now); err != nil {
		t.Fatal(err)
	}
}

func marketArchive(t *testing.T) string {
	t.Helper()
	return makeSkillZip(t, map[string]string{
		"research/SKILL.md": "---\nname: research\ndescription: from market\n---\n\nmarket body\n",
	})
}

// 撞名且未指定处理方式时，报冲突并把建议的后缀名放在 detail 里。
func TestInstallMarketSkillCollisionAsksUser(t *testing.T) {
	svc, paths := newInstallService(t)
	seedLocalSkill(t, svc, paths, "research")

	_, err := svc.InstallArchive(ipc.InstallArchiveRequest{
		ArchivePath: marketArchive(t),
		Slug:        "research",
		Source:      "market",
		SourceURL:   "https://skills.sh/mattpocock/skills/research",
	})
	if err == nil {
		t.Fatal("expected a conflict")
	}
	appErr, ok := err.(*ipc.AppError)
	if !ok {
		t.Fatalf("expected AppError, got %T", err)
	}
	if appErr.Code != ipc.CodeConflict {
		t.Fatalf("code = %q, want %q", appErr.Code, ipc.CodeConflict)
	}
	if appErr.Detail != "research_skills.sh" {
		t.Fatalf("detail = %q, want the suggested name", appErr.Detail)
	}
	// 没有产生任何新目录，原技能也没动。
	if _, err := os.Stat(filepath.Join(paths.Skills, "research_skills.sh")); !os.IsNotExist(err) {
		t.Fatal("no suffixed dir should be created before the user chooses")
	}
}

// 用户选「并存」：装到带后缀的目录，原技能不变。
func TestInstallMarketSkillCollisionResolveSuffix(t *testing.T) {
	svc, paths := newInstallService(t)
	seedLocalSkill(t, svc, paths, "research")

	result, err := svc.InstallArchive(ipc.InstallArchiveRequest{
		ArchivePath: marketArchive(t),
		Slug:        "research",
		Source:      "market",
		SourceURL:   "https://skills.sh/mattpocock/skills/research",
		Resolve:     "suffix",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Slug != "research_skills.sh" {
		t.Fatalf("slug = %q, want research_skills.sh", result.Slug)
	}
	body, err := os.ReadFile(filepath.Join(paths.Skills, "research", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !containsText(string(body), "hand written") {
		t.Fatalf("original skill was overwritten: %s", body)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "research_skills.sh", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

// 用户选「覆盖」：原技能进回收站，市场版占据原名。
func TestInstallMarketSkillCollisionResolveOverwrite(t *testing.T) {
	svc, paths := newInstallService(t)
	seedLocalSkill(t, svc, paths, "research")

	result, err := svc.InstallArchive(ipc.InstallArchiveRequest{
		ArchivePath: marketArchive(t),
		Slug:        "research",
		Source:      "market",
		SourceURL:   "https://skills.sh/mattpocock/skills/research",
		Resolve:     "overwrite",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Slug != "research" {
		t.Fatalf("slug = %q, want research", result.Slug)
	}
	if result.Backup == "" {
		t.Fatal("overwrite should move the old copy to trash")
	}
	body, err := os.ReadFile(filepath.Join(paths.Skills, "research", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !containsText(string(body), "from market") {
		t.Fatalf("skill was not replaced by the market version: %s", body)
	}
}

// 同源重复安装仍然报「已在库中」，不该产生第二个副本。
func TestInstallMarketSkillSameSourceStaysDuplicate(t *testing.T) {
	svc, paths := newInstallService(t)

	archive := marketArchive(t)
	req := ipc.InstallArchiveRequest{
		ArchivePath: archive,
		Slug:        "research",
		Source:      "market",
		SourceURL:   "https://skills.sh/mattpocock/skills/research",
	}
	if _, err := svc.InstallArchive(req); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.conn.Exec(
		"UPDATE skills SET source_repo = 'mattpocock/skills' WHERE slug = 'research'",
	); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.InstallArchive(req); err == nil || !containsText(err.Error(), "已在库中") {
		t.Fatalf("same-source reinstall should be rejected, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "research_skills.sh")); !os.IsNotExist(err) {
		t.Fatal("same-source reinstall must not create a suffixed copy")
	}
}

func containsText(haystack, needle string) bool {
	return len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
