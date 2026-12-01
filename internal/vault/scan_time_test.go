package vault

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestScanKeepsPerSkillUpdatedAt(t *testing.T) {
	paths := appdir.At(t.TempDir())
	alphaDir := filepath.Join(paths.Skills, "alpha")
	betaDir := filepath.Join(paths.Skills, "beta")
	writeSkill(t, alphaDir, "alpha", "first")
	writeSkill(t, betaDir, "beta", "second")

	alphaTime := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	betaTime := time.Date(2026, 7, 8, 9, 10, 11, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(alphaDir, "SKILL.md"), alphaTime, alphaTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(betaDir, "SKILL.md"), betaTime, betaTime); err != nil {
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
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	bySlug := map[string]string{}
	for _, skill := range list {
		bySlug[skill.Slug] = skill.UpdatedAt
	}
	if bySlug["alpha"] == bySlug["beta"] {
		t.Fatalf("skills share updatedAt: %q", bySlug["alpha"])
	}
	if bySlug["alpha"] != alphaTime.Format(time.RFC3339) || bySlug["beta"] != betaTime.Format(time.RFC3339) {
		t.Fatalf("updatedAt = %q / %q", bySlug["alpha"], bySlug["beta"])
	}
}
