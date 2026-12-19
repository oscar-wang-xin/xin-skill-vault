package promptlab

import (
	"strings"
	"testing"
)

func TestIsZeroWidthExcludesJoiners(t *testing.T) {
	cases := []struct {
		name string
		r    rune
		want bool
	}{
		{"zero width space", '\u200b', true},
		{"zero width non joiner", '\u200c', false},
		{"zero width joiner", '\u200d', false},
		{"left to right mark", '\u200e', true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isZeroWidth(tc.r); got != tc.want {
				t.Errorf("isZeroWidth(%U) = %v, want %v", tc.r, got, tc.want)
			}
		})
	}
}

func TestHygienePreservesJoiners(t *testing.T) {
	text := "A" + string('\u200d') + "B" + string('\u200c') + "C" + string('\u200b') + "D"
	rev := Review(text)
	if ruleSet(rev.Findings)[ruleH01] == 0 {
		t.Fatalf("zero width space should trigger H01, findings = %v", ruleNames(rev.Findings))
	}

	out := ApplyFix(text, ruleH01, 0)
	if !out.Changed {
		t.Fatal("H01 should remove the zero width space")
	}
	if strings.ContainsRune(out.Text, '\u200b') {
		t.Errorf("zero width space was not removed: %q", out.Text)
	}
	if !strings.ContainsRune(out.Text, '\u200d') {
		t.Errorf("zero width joiner was removed: %q", out.Text)
	}
	if !strings.ContainsRune(out.Text, '\u200c') {
		t.Errorf("zero width non joiner was removed: %q", out.Text)
	}
}
