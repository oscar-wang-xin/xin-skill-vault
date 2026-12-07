package market

import "testing"

func TestParseSkillsShDetail(t *testing.T) {
	body := []byte(`<meta name="description" content="A relentless interview to sharpen a plan."/>
<div><span>GitHub Stars</span></div><svg></svg><span>335.5K</span>
<div><span>Installs</span></div><div class="x">1.6M</div>`)
	detail := ParseDetail(body)
	if detail.Description != "A relentless interview to sharpen a plan." {
		t.Fatalf("unexpected description: %q", detail.Description)
	}
	if detail.Stars != 335500 {
		t.Fatalf("unexpected stars: %d", detail.Stars)
	}
	if detail.Installs != 1600000 {
		t.Fatalf("unexpected installs: %d", detail.Installs)
	}
}
