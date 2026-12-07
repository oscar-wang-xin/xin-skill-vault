package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const skillsShMaxBytes = 8 << 20

var repoPattern = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
var sitePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?\.[a-z]{2,}$`)

type skillsShEntry struct {
	Source   string `json:"source"`
	SkillID  string `json:"skillId"`
	Name     string `json:"name"`
	Installs int    `json:"installs"`
	Official bool   `json:"isOfficial,omitempty"`
}

// IsSkillsShURL 判断一个市场源是否是 skills.sh。
func IsSkillsShURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "skills.sh" || host == "www.skills.sh"
}

// SearchSkillsSh 调用 skills.sh 的公开搜索 API。
func SearchSkillsSh(ctx context.Context, query string, limit int) ([]Item, error) {
	if strings.TrimSpace(query) == "" {
		return PopularSkillsSh(ctx)
	}
	if limit <= 0 {
		limit = 200
	}
	endpoint := "https://www.skills.sh/api/search?" + url.Values{
		"q":     {query},
		"limit": {fmt.Sprint(limit)},
	}.Encode()
	body, err := getSkillsSh(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Skills []skillsShEntry `json:"skills"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("parse skills.sh search: %w", err)
	}
	return skillsShItems(payload.Skills), nil
}

// PopularSkillsSh 读取 skills.sh 首页的 initialSkills（最常安装）。
func PopularSkillsSh(ctx context.Context) ([]Item, error) {
	body, err := getSkillsSh(ctx, "https://www.skills.sh/")
	if err != nil {
		return nil, err
	}
	entries, err := parseSkillsShHTML(body)
	if err != nil {
		return nil, err
	}
	// 首页之外再补一份 trending，按 source/skillId 去重。
	// trending 条目只代表近期安装量，不冒充累计安装量。
	if trending, err := getSkillsSh(ctx, "https://www.skills.sh/trending"); err == nil {
		if more, err := parseSkillsShHTML(trending); err == nil {
			seen := make(map[string]bool, len(entries))
			for _, entry := range entries {
				seen[entry.Source+"/"+entry.SkillID] = true
			}
			for _, entry := range more {
				key := entry.Source + "/" + entry.SkillID
				if seen[key] {
					continue
				}
				seen[key] = true
				entry.Installs = 0
				entries = append(entries, entry)
			}
		}
	}
	return skillsShItems(entries), nil
}

func getSkillsSh(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "xin-skill-vault")
	client := &http.Client{Timeout: 15 * time.Second}
	var resp *http.Response
	for attempt := 0; ; attempt++ {
		resp, err = client.Do(req)
		if err != nil {
			if attempt >= 2 {
				return nil, fmt.Errorf("fetch skills.sh: %w", err)
			}
		} else if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
			break
		} else if attempt >= 2 {
			defer resp.Body.Close()
			return nil, fmt.Errorf("skills.sh returned HTTP %d", resp.StatusCode)
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(300*(1<<attempt)) * time.Millisecond):
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("skills.sh returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, skillsShMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read skills.sh: %w", err)
	}
	if len(body) > skillsShMaxBytes {
		return nil, fmt.Errorf("skills.sh response exceeds 8 MB")
	}
	return body, nil
}

func parseSkillsShHTML(body []byte) ([]skillsShEntry, error) {
	text := string(body)
	// Next.js RSC 把 initialSkills 序列化在 JS 字符串里，引号是转义的。
	marker := `initialSkills\":`
	index := strings.Index(text, marker)
	if index < 0 {
		marker = `initialSkills":`
		index = strings.Index(text, marker)
	}
	if index < 0 {
		return nil, fmt.Errorf("skills.sh page has no initialSkills")
	}
	raw := text[index+len(marker):]
	raw = strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(raw)
	var entries []skillsShEntry
	if err := json.NewDecoder(strings.NewReader(raw)).Decode(&entries); err != nil {
		return nil, fmt.Errorf("parse skills.sh initialSkills: %w", err)
	}
	return entries, nil
}

func skillsShItems(entries []skillsShEntry) []Item {
	out := make([]Item, 0, len(entries))
	seen := map[string]bool{}
	for _, entry := range entries {
		source := strings.TrimSpace(entry.Source)
		skillID := strings.TrimSpace(entry.SkillID)
		name := strings.TrimSpace(entry.Name)
		site := !repoPattern.MatchString(source) && sitePattern.MatchString(source)
		if (site == false && !repoPattern.MatchString(source)) || skillID == "" {
			continue
		}
		id := source + "/" + skillID
		if seen[id] {
			continue
		}
		seen[id] = true
		if name == "" {
			name = skillID
		}
		item := Item{
			ID:       id,
			Slug:     skillID,
			Name:     name,
			Author:   strings.SplitN(source, "/", 2)[0],
			Source:   "skills.sh",
			Site:     site,
			Installs: entry.Installs,
			Official: entry.Official,
		}
		if site {
			item.Homepage = "https://skills.sh/site/" + source + "/" + skillID
		} else {
			item.Repo = source
			item.Homepage = "https://skills.sh/" + source + "/" + skillID
		}
		out = append(out, item)
	}
	return out
}
