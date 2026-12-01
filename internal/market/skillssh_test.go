package market

import "testing"

func TestParseSkillsShRSC(t *testing.T) {
	html := `<script>self.__next_f.push([1,"...initialSkills\":[{\"source\":\"vercel-labs/agent-skills\",\"skillId\":\"vercel-react-best-practices\",\"name\":\"vercel-react-best-practices\",\"installs\":936939},{\"source\":\"open.feishu.cn\",\"skillId\":\"lark-event\",\"name\":\"lark-event\",\"installs\":942025}]\n"])</script>`
	entries, err := parseSkillsShHTML([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].SkillID != "vercel-react-best-practices" {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestSkillsShItemsKeepsWebsiteSources(t *testing.T) {
	items := skillsShItems([]skillsShEntry{
		{Source: "vercel-labs/agent-skills", SkillID: "react", Name: "react", Installs: 10},
		{Source: "open.feishu.cn", SkillID: "lark-event", Installs: 20},
	})
	if len(items) != 2 || items[0].Repo != "vercel-labs/agent-skills" || !items[1].Site {
		t.Fatalf("items = %+v", items)
	}
}

func TestIsSkillsShURL(t *testing.T) {
	for _, raw := range []string{"https://skills.sh/", "https://www.skills.sh/trending", "https://SKILLS.SH"} {
		if !IsSkillsShURL(raw) {
			t.Fatalf("expected %q to be skills.sh", raw)
		}
	}
	for _, raw := range []string{"https://example.com/skills.sh", "not a url", "https://skills.sh.example.com/"} {
		if IsSkillsShURL(raw) {
			t.Fatalf("did not expect %q to be skills.sh", raw)
		}
	}
}
