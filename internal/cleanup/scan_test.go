package cleanup

import (
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/fsx"
)

func writeVersionDir(t *testing.T, root, name string, bytes int) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "payload.bin"), make([]byte, bytes), 0o644); err != nil {
		t.Fatal(err)
	}
}

func versionedRule(root string, keep int) Rule {
	return Rule{
		ID:         "test-releases",
		Label:      "Test",
		Category:   CategoryVersion,
		Root:       root,
		DirPattern: `^\d+\.\d+\.\d+-`,
		Keep:       KeepPolicy{Kind: "newest", Count: keep},
		Risk:       RiskSafe,
		Evidence:   "test fixture",
	}
}

func TestScanVersionedKeepsNewestBySemver(t *testing.T) {
	root := t.TempDir()
	writeVersionDir(t, root, "0.1.0-x", 10)
	writeVersionDir(t, root, "0.10.0-x", 20)
	writeVersionDir(t, root, "0.2.0-x", 30)
	writeVersionDir(t, root, "not-a-version", 40)

	rep, err := Scan([]Rule{versionedRule(root, 1)})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(rep.Items) != 3 {
		t.Fatalf("got %d items, want 3 (non-version dirs are ignored)", len(rep.Items))
	}
	if rep.Items[0].Version != "0.10.0" {
		t.Fatalf("first item = %q, want 0.10.0 (numeric, not lexical order)", rep.Items[0].Version)
	}
	if !rep.Items[0].Keep {
		t.Fatal("the newest version must be kept")
	}
	for _, it := range rep.Items[1:] {
		if it.Keep {
			t.Fatalf("%s should not be kept", it.Version)
		}
	}
	// Total counts only the three version directories: 10 + 20 + 30.
	if want := int64(40); rep.Reclaim != want {
		t.Fatalf("Reclaim = %d, want %d", rep.Reclaim, want)
	}
	if want := int64(60); rep.Total != want {
		t.Fatalf("Total = %d, want %d", rep.Total, want)
	}
}

func TestScanKeepsNothingWhenCountIsZero(t *testing.T) {
	root := t.TempDir()
	writeVersionDir(t, root, "1.0.0-a", 10)

	rep, err := Scan([]Rule{versionedRule(root, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Items) != 1 || rep.Items[0].Keep {
		t.Fatalf("expected one non-kept item, got %+v", rep.Items)
	}
}

func TestScanPlainRootCountsFilesAndReportsMissing(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.log"), make([]byte, 7), 0o644); err != nil {
		t.Fatal(err)
	}
	rules := []Rule{
		{ID: "plain", Root: root, Keep: KeepPolicy{Kind: "all"}, Risk: RiskSafe, Evidence: "fixture"},
		{ID: "gone", Root: filepath.Join(root, "missing"), Keep: KeepPolicy{Kind: "all"}, Risk: RiskSafe, Evidence: "fixture"},
	}
	rep, err := Scan(rules)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Items) != 1 || rep.Items[0].Files != 1 || rep.Items[0].Size != 7 {
		t.Fatalf("unexpected items: %+v", rep.Items)
	}
	if len(rep.Missing) != 1 || rep.Missing[0] != "gone" {
		t.Fatalf("Missing = %v, want [gone]", rep.Missing)
	}
}

func TestBelongsToAny(t *testing.T) {
	root := t.TempDir()
	writeVersionDir(t, root, "1.2.3-win", 1)
	rules := []Rule{versionedRule(root, 1)}

	cases := []struct {
		name string
		path string
		want bool
	}{
		{"version dir itself", filepath.Join(root, "1.2.3-win"), true},
		{"file inside version dir", filepath.Join(root, "1.2.3-win", "payload.bin"), false},
		{"non-version dir", filepath.Join(root, "other"), false},
		{"root itself", root, false},
		{"outside root", filepath.Join(filepath.Dir(root), "elsewhere"), false},
		{"parent escape", filepath.Join(root, "..", "escape"), false},
	}
	for _, c := range cases {
		if got := belongsToAny(rules, c.path); got != c.want {
			t.Errorf("%s: belongsToAny = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDeleteRejectsPathOutsideRules(t *testing.T) {
	root := t.TempDir()
	rules := []Rule{versionedRule(root, 1)}
	outside := filepath.Join(t.TempDir(), "keep-me")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Delete(rules, []string{outside}); err == nil {
		t.Fatal("expected Delete to refuse a path outside every rule")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("the outside file must be untouched: %v", err)
	}
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	got, err := fsx.ExpandHome("~/.codex/packages")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".codex", "packages")
	if got != want {
		t.Fatalf("expandHome = %q, want %q", got, want)
	}
	if plain, _ := fsx.ExpandHome(`D:\x`); plain != `D:\x` {
		t.Fatalf("absolute paths must pass through unchanged, got %q", plain)
	}
}

func TestVersionOf(t *testing.T) {
	if v, ok := versionOf("0.177.3-x86_64-pc-windows-msvc"); !ok || v != [3]int{0, 177, 3} {
		t.Fatalf("versionOf = %v %v", v, ok)
	}
	if _, ok := versionOf("standalone"); ok {
		t.Fatal("expected non-version name to be rejected")
	}
	if got := versionOf2("0.177.3-x86_64"); got != "0.177.3" {
		t.Fatalf("versionOf2 = %q", got)
	}
}
