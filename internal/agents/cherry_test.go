package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCherrySkillsPathUsesRelocatedUserData(t *testing.T) {
	home := t.TempDir()
	userData := filepath.Join(t.TempDir(), "CherryStudio")
	if err := os.MkdirAll(filepath.Join(userData, "Data", "Skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".cherrystudio"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `{"app.user_data_path":{"C:\\App\\Cherry Studio\\Cherry Studio.exe":` + quoteJSON(userData) + `}}`
	if err := os.WriteFile(filepath.Join(home, ".cherrystudio", "boot-config.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	fallback := filepath.Join(home, "AppData", "CherryStudio", "Data", "Skills")
	got := CherrySkillsPath(home, fallback)
	want := filepath.Join(userData, "Data", "Skills")
	if got != want {
		t.Fatalf("CherrySkillsPath = %q, want %q", got, want)
	}
}

func TestCherrySkillsPathFallsBackWhenNoRelocation(t *testing.T) {
	home := t.TempDir()
	fallback := filepath.Join(home, "AppData", "CherryStudio", "Data", "Skills")
	if got := CherrySkillsPath(home, fallback); got != fallback {
		t.Fatalf("CherrySkillsPath = %q, want fallback %q", got, fallback)
	}
}

func TestCherrySkillsPathIgnoresMissingTarget(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".cherrystudio"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `{"app.user_data_path":{"exe":"` + filepath.Join(home, "missing") + `"}}`
	if err := os.WriteFile(filepath.Join(home, ".cherrystudio", "boot-config.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := filepath.Join(home, "AppData", "CherryStudio", "Data", "Skills")
	if got := CherrySkillsPath(home, fallback); got != fallback {
		t.Fatalf("CherrySkillsPath = %q, want fallback %q", got, fallback)
	}
}

func quoteJSON(value string) string {
	raw, _ := jsonMarshalString(value)
	return raw
}

func jsonMarshalString(value string) (string, error) {
	raw, err := json.Marshal(value)
	return string(raw), err
}
