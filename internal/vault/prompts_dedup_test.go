package vault

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/ipc"
)

// 保存新版本时，内容完全一致就不应该制造重复版本。
func TestUpdatePromptNewVersionSkipsIdenticalContent(t *testing.T) {
	svc, _ := newInstallService(t)
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "Dedup Test", Category: "tests", Body: "same body", Tags: []string{"a", "b"},
	})
	if err != nil {
		t.Fatal(err)
	}

	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "Dedup Test", Category: "tests", Body: "same body",
		Tags: []string{"a", "b"}, NewVersion: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version != 1 || len(saved.Versions) != 1 {
		t.Fatalf("identical save changed versions: version=%d versions=%d", saved.Version, len(saved.Versions))
	}

	v2Path := filepath.Join(filepath.Dir(created.FilePath), created.ID+"-v2.md")
	if _, err := os.Stat(v2Path); !os.IsNotExist(err) {
		t.Fatalf("v2 file should not exist, stat err = %v", err)
	}
	var count int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ?", created.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("prompt_versions count = %d, want 1", count)
	}
}

func TestUpdatePromptNewVersionSavesChangedContent(t *testing.T) {
	svc, _ := newInstallService(t)
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{
		Title: "Dedup Test", Category: "tests", Body: "first body", Tags: []string{"a"},
	})
	if err != nil {
		t.Fatal(err)
	}

	saved, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{
		ID: created.ID, Title: "Dedup Test", Category: "tests", Body: "second body",
		Tags: []string{"a"}, NewVersion: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version != 2 || len(saved.Versions) != 2 {
		t.Fatalf("changed save did not create a version: version=%d versions=%d", saved.Version, len(saved.Versions))
	}
	if saved.Versions[0].Tag != "v2" || saved.Versions[0].Body != "second body" {
		t.Fatalf("latest version = %+v", saved.Versions[0])
	}
}
