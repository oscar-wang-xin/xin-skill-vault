package agents

import "testing"

func TestProjectDir(t *testing.T) {
	for _, id := range []string{"claude-code", "cursor", "jetbrains-ai", "neovim", "some-new-agent"} {
		if dir, ok := ProjectDir(id); !ok || dir == "" {
			t.Fatalf("ProjectDir(%q) = %q, %v", id, dir, ok)
		}
	}
	if _, ok := ProjectDir("../evil"); ok {
		t.Fatal("unsafe id should be rejected")
	}
	if len(KnownProjectDirs()) < 30 {
		t.Fatal("catalog unexpectedly small")
	}
	seen := map[string]bool{}
	for _, entry := range Entries {
		if seen[entry.ID] {
			t.Fatalf("duplicate agent id %q", entry.ID)
		}
		seen[entry.ID] = true
		if _, ok := ProjectDir(entry.ID); !ok {
			t.Fatalf("missing project dir for %q", entry.ID)
		}
	}
	if len(Entries) < 80 {
		t.Fatalf("agent catalog has %d entries, want at least 80", len(Entries))
	}
}
