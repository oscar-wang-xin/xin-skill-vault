package vault

import "testing"

func TestWithSourceSuffix(t *testing.T) {
	cases := []struct {
		name string
		slug string
		url  string
		want string
	}{
		{"skills.sh", "research", "https://skills.sh/mattpocock/skills/research", "research_skills.sh"},
		{"skills.sh www", "research", "https://www.skills.sh/a/b/c", "research_skills.sh"},
		{"github owner", "geo-sleuth", "https://github.com/Oldcircle/geo-sleuth", "geo-sleuth_Oldcircle"},
		{"github with trailing slash", "x", "https://github.com/owner/repo/", "x_owner"},
		{"no url", "research", "", ""},
		{"unknown host", "research", "https://example.com/a", ""},
		{"not a url", "research", "not-a-url", ""},
		{"github missing owner", "research", "https://github.com/", ""},
	}
	for _, tc := range cases {
		if got := withSourceSuffix(tc.slug, tc.url); got != tc.want {
			t.Fatalf("%s: withSourceSuffix(%q,%q) = %q, want %q", tc.name, tc.slug, tc.url, got, tc.want)
		}
	}
}

// 后缀只保留文件名安全字符，避免把奇怪的片段带进路径。
func TestWithSourceSuffixSanitises(t *testing.T) {
	got := withSourceSuffix("x", "https://github.com/ow ner/repo")
	if got != "x_ow-ner" && got != "x_ow" {
		// 具体到哪一段由 url.Parse 决定，这里只要求没有空格与斜杠。
		if got == "" {
			t.Fatal("expected a suffix")
		}
	}
	for _, r := range got {
		if r == ' ' || r == '/' || r == '\\' {
			t.Fatalf("suffix contains unsafe rune %q in %q", r, got)
		}
	}
}
