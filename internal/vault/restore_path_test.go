package vault

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/db"
)

func TestValidateRestoreRejectsUnsafeDistribution(t *testing.T) {
	paths := appdir.At(t.TempDir())
	if err := paths.EnsureAppDirs(); err != nil {
		t.Fatal(err)
	}
	skillPath := filepath.Join(paths.Skills, "demo")
	agentPath := filepath.Join(paths.Home, "agent")
	outside := filepath.Join(paths.Home, "outside", "demo")
	for _, dir := range []string{skillPath, agentPath, filepath.Dir(outside)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	dbPath := filepath.Join(paths.AppDir, "unsafe.sqlite")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(conn); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := conn.Exec(`INSERT INTO agents (id, name, path) VALUES ('a', 'Agent', ?)`, agentPath); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO skills (id, slug, name, path, created_at, updated_at) VALUES ('s', 'demo', 'Demo', ?, ?, ?)`, skillPath, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO skill_agents (skill_id, agent_id, target_path, installed_at) VALUES ('s', 'a', ?, ?)`, outside, now); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	if err := validateRestoreDB(dbPath, paths); err == nil {
		t.Fatal("expected restore with target outside agent root to be rejected")
	}
}
