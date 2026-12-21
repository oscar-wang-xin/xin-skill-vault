package market

import "testing"

func TestSanitizePreviewField(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain svg ok", `  <svg viewBox="0 0 10 10"><rect width="10" height="10"/></svg>  `, `<svg viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`},
		{"https url ok", "https://example.com/a.png", "https://example.com/a.png"},
		{"data image ok", "data:image/png;base64,AAAA", "data:image/png;base64,AAAA"},
		{"empty", "   ", ""},
		{"svg onload dropped", `<svg onload="alert(1)"></svg>`, ""},
		{"svg onmouseover dropped", `<svg><rect onmouseover = "x()"/></svg>`, ""},
		{"script tag dropped", `<svg><script>alert(1)</script></svg>`, ""},
		{"foreignObject dropped", `<svg><foreignObject><img src=x></foreignObject></svg>`, ""},
		{"iframe dropped", `<iframe src="https://evil"></iframe>`, ""},
		{"javascript url dropped", "javascript:alert(1)", ""},
	}
	for _, tc := range cases {
		if got := SanitizePreviewField(tc.in); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
