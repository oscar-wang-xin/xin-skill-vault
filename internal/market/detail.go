package market

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Detail 是 skills.sh 详情页上的展示信息。
type Detail struct {
	Description string
	Installs    int
	Stars       int
}

var (
	metaDescriptionPattern = regexp.MustCompile(`(?is)<meta[^>]+name="description"[^>]+content="([^"]*)"`)
	starsValuePattern      = regexp.MustCompile(`(?is)</svg>\s*<span>([0-9][0-9.,]*[KMB]?)</span>`)
	installsValuePattern   = regexp.MustCompile(`(?is)<div[^>]*>([0-9][0-9.,]*[KMB]?)</div>`)
)

// IsSkillsShDetailURL 判断 URL 是否是 skills.sh 技能详情页。
func IsSkillsShDetailURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host != "skills.sh" && host != "www.skills.sh" {
		return false
	}
	return strings.TrimSpace(u.Path) != "" && u.Path != "/"
}

// FetchDetail 读取 skills.sh 技能详情页，提取简介、安装量与 GitHub Stars。
func FetchDetail(ctx context.Context, rawURL string) (Detail, error) {
	if !IsSkillsShDetailURL(rawURL) {
		return Detail{}, fmt.Errorf("不是 skills.sh 技能详情地址")
	}
	body, err := getSkillsSh(ctx, strings.TrimSpace(rawURL))
	if err != nil {
		return Detail{}, err
	}
	return ParseDetail(body), nil
}

// ParseDetail 解析详情页 HTML；拆出来便于测试。
func ParseDetail(body []byte) Detail {
	result := Detail{}
	if m := metaDescriptionPattern.FindSubmatch(body); len(m) > 1 {
		result.Description = strings.TrimSpace(html.UnescapeString(string(m[1])))
	}

	if idx := bytes.Index(body, []byte("GitHub Stars")); idx >= 0 {
		if m := starsValuePattern.FindSubmatch(body[idx:]); len(m) > 1 {
			result.Stars = parseCompactNumber(string(m[1]))
		}
	}
	if result.Installs == 0 {
		if idx := bytes.Index(body, []byte(">Installs</span>")); idx >= 0 {
			if m := installsValuePattern.FindSubmatch(body[idx:]); len(m) > 1 {
				result.Installs = parseCompactNumber(string(m[1]))
			}
		}
	}
	return result
}

func parseCompactNumber(raw string) int {
	text := strings.ToUpper(strings.TrimSpace(strings.ReplaceAll(raw, ",", "")))
	if text == "" {
		return 0
	}
	multiplier := 1.0
	switch text[len(text)-1] {
	case 'K':
		multiplier = 1_000
		text = text[:len(text)-1]
	case 'M':
		multiplier = 1_000_000
		text = text[:len(text)-1]
	case 'B':
		multiplier = 1_000_000_000
		text = text[:len(text)-1]
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0
	}
	return int(math.Round(value * multiplier))
}
