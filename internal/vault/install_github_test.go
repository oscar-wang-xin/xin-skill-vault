package vault

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

func TestParseGitHubSkillURL(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		wantGitHub bool
		wantSource string
		wantBranch string
		wantSub    string
		wantErr    string
	}{
		{
			name:       "repository root",
			raw:        "https://github.com/acme/skills",
			wantGitHub: true,
			wantSource: "acme/skills",
		},
		{
			name:       "tree skill directory",
			raw:        "https://github.com/acme/skills/tree/main/skills/writer",
			wantGitHub: true,
			wantSource: "acme/skills",
			wantBranch: "main",
			wantSub:    "skills/writer",
		},
		{
			name:       "blob skill file",
			raw:        "https://github.com/acme/skills/blob/main/skills/writer/SKILL.md",
			wantGitHub: true,
			wantSource: "acme/skills",
			wantBranch: "main",
			wantSub:    "skills/writer",
		},
		{
			name:       "raw skill file",
			raw:        "https://raw.githubusercontent.com/acme/skills/main/skills/writer/SKILL.md",
			wantGitHub: true,
			wantSource: "acme/skills",
			wantBranch: "main",
			wantSub:    "skills/writer",
		},
		{
			name:       "zip archive stays generic",
			raw:        "https://github.com/acme/skills/archive/refs/heads/main.zip",
			wantGitHub: false,
		},
		{
			name:       "other host",
			raw:        "https://example.com/skill.zip",
			wantGitHub: false,
		},
		{
			name:       "missing repo",
			raw:        "https://github.com/acme",
			wantGitHub: true,
			wantErr:    "owner/repo",
		},
		{
			name:       "unsupported github page",
			raw:        "https://github.com/acme/skills/issues",
			wantGitHub: true,
			wantErr:    "无法识别",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ref, isGitHub, err := parseGitHubSkillURL(test.raw)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("want error containing %q, got %v", test.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if isGitHub != test.wantGitHub {
				t.Fatalf("isGitHub = %v, want %v", isGitHub, test.wantGitHub)
			}
			if !test.wantGitHub {
				return
			}
			if ref.Source != test.wantSource || ref.Branch != test.wantBranch || ref.Subpath != test.wantSub {
				t.Fatalf("ref = %+v, want source=%q branch=%q subpath=%q",
					ref, test.wantSource, test.wantBranch, test.wantSub)
			}
		})
	}
}

func TestFindSkillInRepo(t *testing.T) {
	t.Run("skill at root", func(t *testing.T) {
		root := t.TempDir()
		writeSkill(t, root, "root-skill", "root skill")
		got, err := findSkillInRepo(root, "")
		if err != nil {
			t.Fatal(err)
		}
		if got != root {
			t.Fatalf("got %q, want %q", got, root)
		}
	})

	t.Run("single nested skill", func(t *testing.T) {
		root := t.TempDir()
		writeSkill(t, filepath.Join(root, "skills", "writer"), "writer", "writer skill")
		got, err := findSkillInRepo(root, "")
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Join(root, "skills", "writer") {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("explicit subpath", func(t *testing.T) {
		root := t.TempDir()
		want := filepath.Join(root, "skills", "writer")
		writeSkill(t, want, "writer", "writer skill")
		writeSkill(t, filepath.Join(root, "skills", "other"), "other", "other skill")
		got, err := findSkillInRepo(root, "skills/writer")
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("multiple skills need explicit path", func(t *testing.T) {
		root := t.TempDir()
		writeSkill(t, filepath.Join(root, "one"), "one", "one")
		writeSkill(t, filepath.Join(root, "two"), "two", "two")
		_, err := findSkillInRepo(root, "")
		if err == nil || !strings.Contains(err.Error(), "2 个技能") {
			t.Fatalf("want multiple-skill error, got %v", err)
		}
	})

	t.Run("missing subpath", func(t *testing.T) {
		root := t.TempDir()
		_, err := findSkillInRepo(root, "skills/missing")
		if err == nil || !strings.Contains(err.Error(), "目录不存在") {
			t.Fatalf("want missing-directory error, got %v", err)
		}
	})
}

func TestInstallFromGitHubSkillURL(t *testing.T) {
	archive := makeSkillZip(t, map[string]string{
		"repo-main/skills/writer/SKILL.md": "---\nname: writer\ndescription: writer skill\n---\n\nbody\n",
		"repo-main/skills/other/SKILL.md":  "---\nname: other\ndescription: other skill\n---\n\nbody\n",
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, archive)
	}))
	defer server.Close()

	oldBase := githubCodeloadBase
	githubCodeloadBase = server.URL + "/"
	defer func() { githubCodeloadBase = oldBase }()

	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	result, err := svc.InstallFromURL(ipc.InstallURLRequest{
		URL:       "https://github.com/acme/skills/tree/main/skills/writer",
		SourceURL: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Slug != "writer" {
		t.Fatalf("slug = %q, want writer", result.Slug)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "writer", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "other")); !os.IsNotExist(err) {
		t.Fatalf("unexpected other skill install: %v", err)
	}
	if _, err := svc.InstallFromURL(ipc.InstallURLRequest{
		URL: "https://github.com/acme/skills/tree/main/skills/writer",
	}); err == nil || !strings.Contains(err.Error(), "已在库中") {
		t.Fatalf("want duplicate-install error, got %v", err)
	}
}

func TestInstallGitHubRepoRootSkill(t *testing.T) {
	archive := makeSkillZip(t, map[string]string{
		"writer-main/SKILL.md": "---\nname: writer\ndescription: writer skill\n---\n\nbody\n",
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, archive)
	}))
	defer server.Close()

	oldBase := githubCodeloadBase
	githubCodeloadBase = server.URL + "/"
	defer func() { githubCodeloadBase = oldBase }()

	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	result, err := svc.InstallFromURL(ipc.InstallURLRequest{
		URL: "https://github.com/acme/writer/tree/main",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Slug != "writer" {
		t.Fatalf("slug = %q, want writer", result.Slug)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "writer", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}
