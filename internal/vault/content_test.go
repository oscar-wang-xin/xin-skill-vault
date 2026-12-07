package vault

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestSkillContentSnapshotsAndRestore(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "first")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := svc.conn.QueryRow("SELECT id FROM skills WHERE slug = 'alpha'").Scan(&id); err != nil {
		t.Fatal(err)
	}

	content, err := svc.GetSkillContent(id)
	if err != nil || !strings.Contains(content.Content, "first") {
		t.Fatalf("get content: %+v, %v", content, err)
	}

	updated := "---\nname: alpha\ndescription: second\nversion: 2.0.0\n---\n\nbody v2\n"
	saved, err := svc.SaveSkillContent(ipc.SaveSkillContentRequest{SkillID: id, Content: updated})
	if err != nil || !strings.Contains(saved.Content, "second") {
		t.Fatalf("save content: %+v, %v", saved, err)
	}
	note, err := svc.GetSkillNote(id)
	if err != nil || note.Body != "" {
		t.Fatalf("empty note = %+v, err = %v", note, err)
	}
	if _, err := svc.SaveSkillNote(ipc.SaveSkillNoteRequest{SkillID: id, Body: "remember this"}); err != nil {
		t.Fatal(err)
	}
	note, err = svc.GetSkillNote(id)
	if err != nil || note.Body != "remember this" {
		t.Fatalf("saved note = %+v, err = %v", note, err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 1 || !list[0].Note {
		t.Fatalf("list note flag = %+v, err = %v", list, err)
	}
	if _, err := svc.SaveSkillNote(ipc.SaveSkillNoteRequest{SkillID: id, Body: "  "}); err != nil {
		t.Fatal(err)
	}
	list, err = svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 1 || list[0].Note {
		t.Fatalf("empty note flag = %+v, err = %v", list, err)
	}
	versions, err := svc.ListSkillVersions(id)
	if err != nil || len(versions) != 1 {
		t.Fatalf("versions = %+v, err = %v", versions, err)
	}

	restored, err := svc.RestoreSkillVersion(ipc.RestoreSkillVersionRequest{SkillID: id, VersionID: versions[0].ID})
	if err != nil || !strings.Contains(restored.Content, "first") {
		t.Fatalf("restore content: %+v, %v", restored, err)
	}
	versions, err = svc.ListSkillVersions(id)
	if err != nil || len(versions) != 2 {
		t.Fatalf("versions after restore = %+v, err = %v", versions, err)
	}
}

func TestExportSkillsWritesActualFiles(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "export")
	if err := os.WriteFile(filepath.Join(paths.Skills, "alpha", "references.md"), []byte("ref\n"), 0o644); err != nil {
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
	var id string
	if err := svc.conn.QueryRow("SELECT id FROM skills WHERE slug = 'alpha'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(home, "skills.zip")
	if err := svc.writeSkillsZip([]string{id}, dest); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	found := map[string]bool{}
	for _, file := range reader.File {
		found[file.Name] = true
	}
	if !found["alpha/SKILL.md"] || !found["alpha/references.md"] {
		t.Fatalf("zip entries = %v", found)
	}
}
