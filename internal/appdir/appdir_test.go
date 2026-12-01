package appdir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAtUsesFixedLayout(t *testing.T) {
	home := t.TempDir()
	p := At(home)
	if got, want := p.Skills, filepath.Join(home, ".xin", "skills"); got != want {
		t.Fatalf("skills = %q, want %q", got, want)
	}
	if got, want := p.AppDir, filepath.Join(home, ".xin-skill-vault"); got != want {
		t.Fatalf("app dir = %q, want %q", got, want)
	}
	if got, want := p.DBFile, filepath.Join(home, ".xin-skill-vault", "vault.db"); got != want {
		t.Fatalf("db = %q, want %q", got, want)
	}
}

func TestEnsureAppDirsNeverCreatesSkills(t *testing.T) {
	home := t.TempDir()
	p := At(home)
	if err := p.EnsureAppDirs(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.AppDir); err != nil {
		t.Fatalf("app dir not created: %v", err)
	}
	if _, err := os.Stat(p.Skills); !os.IsNotExist(err) {
		t.Fatalf("skills dir must stay untouched, stat err = %v", err)
	}
}

func TestExpandPath(t *testing.T) {
	t.Setenv("XSV_TEST_DIR", "hello")
	p := At(t.TempDir())
	if got := p.ExpandPath("~/x"); got != filepath.Join(p.Home, "x") {
		t.Fatalf("~ expansion = %q", got)
	}
	if got := p.ExpandPath("%XSV_TEST_DIR%/x"); got != filepath.Join("hello", "x") {
		t.Fatalf("%%VAR%% expansion = %q", got)
	}
	if got := p.ExpandPath("${XSV_TEST_DIR}/y"); got != filepath.Join("hello", "y") {
		t.Fatalf("$VAR expansion = %q", got)
	}
}
