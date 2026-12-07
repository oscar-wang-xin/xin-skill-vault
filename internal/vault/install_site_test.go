package vault

import "testing"

func TestParseSkillsShSiteURL(t *testing.T) {
	ref, err := parseSkillsShSiteURL("https://www.skills.sh/site/open.feishu.cn/lark-approval")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Domain != "open.feishu.cn" || ref.Skill != "lark-approval" || ref.URL != "https://skills.sh/site/open.feishu.cn/lark-approval" {
		t.Fatalf("ref = %+v", ref)
	}
	for _, raw := range []string{
		"http://skills.sh/site/open.feishu.cn/lark-approval",
		"https://skills.sh/site/../etc/passwd",
		"https://example.com/site/open.feishu.cn/lark-approval",
		"https://skills.sh/site/open.feishu.cn",
	} {
		if _, err := parseSkillsShSiteURL(raw); err == nil {
			t.Fatalf("expected %q to fail", raw)
		}
	}
}

func TestSafeSiteRelative(t *testing.T) {
	for _, raw := range []string{"SKILL.md", "references/one.md", "a/b/c.txt"} {
		if _, err := safeSiteRelative(raw); err != nil {
			t.Fatalf("%q should be safe: %v", raw, err)
		}
	}
	for _, raw := range []string{"", "../x", "/etc/passwd", `a\b`, "a:b", "a/../b"} {
		if _, err := safeSiteRelative(raw); err == nil {
			t.Fatalf("%q should be rejected", raw)
		}
	}
}
