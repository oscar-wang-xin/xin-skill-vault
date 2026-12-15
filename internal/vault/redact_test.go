package vault

import (
	"path/filepath"
	"strings"
	"testing"

	"xinskillvault/internal/appdir"
)

func TestRedactPathRewritesOnlyTheHomePrefix(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "alice")
	svc := &Service{paths: appdir.Paths{Home: home}}

	inside := filepath.Join(home, ".xin", "skills")
	if got := svc.redactPath(inside); got != filepath.Join("~", ".xin", "skills") {
		t.Fatalf("redactPath(%q) = %q", inside, got)
	}

	outside := filepath.Join(string(filepath.Separator), "srv", "skills")
	if got := svc.redactPath(outside); got != outside {
		t.Fatalf("redactPath must leave paths outside home alone, got %q", got)
	}

	// 空路径不能变成单独的 ~。
	if got := svc.redactPath(""); got != "" {
		t.Fatalf("redactPath(\"\") = %q", got)
	}
}

func TestRedactTextReplacesEveryOccurrence(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "alice")
	svc := &Service{paths: appdir.Paths{Home: home}}

	line := "scan " + filepath.Join(home, "skills") + " then " + filepath.Join(home, "prompts")
	got := svc.redactText(line)
	if strings.Contains(got, home) {
		t.Fatalf("redactText left the home directory in place: %q", got)
	}
	if strings.Count(got, "~") != 2 {
		t.Fatalf("redactText = %q, want two ~", got)
	}
}

func TestRedactWithoutHomeIsIdentity(t *testing.T) {
	svc := &Service{}
	if got := svc.redactText("/tmp/x"); got != "/tmp/x" {
		t.Fatalf("redactText = %q", got)
	}
	if got := svc.redactPath("/tmp/x"); got != "/tmp/x" {
		t.Fatalf("redactPath = %q", got)
	}
}
