// 推荐清单：一份可远程更新的静态 JSON，列出精选 Skill 与推荐理由。
//
// 清单字段使用 snake_case，与发布端保持一致的线上格式；解析时同时兼容
// 早期 camelCase 写法，避免旧清单直接失效。
package market

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	maxRecommendBytes = 4 << 20
	// recommendSchemaVersion 是当前支持的清单格式版本。
	recommendSchemaVersion = 1
)

// RecommendFeed 是推荐清单文件的结构。
type RecommendFeed struct {
	SchemaVersion int              `json:"-"`
	Version       string           `json:"version,omitempty"`
	UpdatedAt     string           `json:"updated_at,omitempty"`
	Title         string           `json:"title,omitempty"`
	Description   string           `json:"description,omitempty"`
	Skills        []RecommendSkill `json:"skills"`
}

// RecommendSkill 是一条推荐。
//
// 只有 name 是必需的；其余字段缺省时按空值处理，不影响整条展示。
type RecommendSkill struct {
	ID          string   `json:"id,omitempty"`
	Name        string   `json:"name"`
	Title       string   `json:"title,omitempty"`
	Category    string   `json:"category,omitempty"`
	Summary     string   `json:"summary,omitempty"`
	Description string   `json:"description,omitempty"`
	Note        string   `json:"note,omitempty"`
	Reason      string   `json:"reason,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	URL         string   `json:"url,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
	Version     string   `json:"version,omitempty"`
	Author      string   `json:"author,omitempty"`
	Updated     string   `json:"update_date,omitempty"`
	Created     string   `json:"created_date,omitempty"`
	Repo        string   `json:"repo,omitempty"`
	Stars       int      `json:"stars,omitempty"`
	Downloads   any      `json:"downloads,omitempty"`
	InstallURL  string   `json:"install_url,omitempty"`
	Source      string   `json:"source,omitempty"`
}

// DisplayName 返回清单里的标题：优先 title，其次 name。
func (s RecommendSkill) DisplayName() string {
	if strings.TrimSpace(s.Title) != "" {
		return strings.TrimSpace(s.Title)
	}
	return strings.TrimSpace(s.Name)
}

// InstallSource 返回安装该技能时应传给网址安装链路的地址。
//
// 优先 install_url（清单作者指定的干净入口），其次 download_url / url，
// 最后用 repo 拼成 GitHub 地址。
func (s RecommendSkill) InstallSource() string {
	for _, candidate := range []string{s.InstallURL, s.URL, s.Homepage} {
		if v := strings.TrimSpace(candidate); v != "" {
			return v
		}
	}
	if repo := strings.TrimSpace(s.Repo); repo != "" {
		return "https://github.com/" + repo
	}
	return ""
}

// DownloadCount 把 downloads 归一成整数：清单里可能是数字、字符串或留空。
func (s RecommendSkill) DownloadCount() int {
	switch v := s.Downloads.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err == nil {
			return n
		}
	}
	return 0
}

// recommendRaw 是解析用的中间结构：兼容 snake_case 与 camelCase 两套键名，
// 同时把 schemaVersion 当成数字或字符串都读得进来。
type recommendRaw struct {
	SchemaVersion  json.RawMessage  `json:"schema_version"`
	SchemaVersion2 json.RawMessage  `json:"schemaVersion"`
	Version        string           `json:"version"`
	UpdatedAt      string           `json:"updated_at"`
	UpdatedAt2     string           `json:"updatedAt"`
	Title          string           `json:"title"`
	Description    string           `json:"description"`
	Skills         []RecommendSkill `json:"skills"`
}

// RecommendResult 是一次抓取的结果：未变化时 Feed 为空，调用方应复用缓存。
type RecommendResult struct {
	Feed         RecommendFeed
	NotModified  bool
	ETag         string
	LastModified string
}

// FetchRecommend 下载并解析推荐清单；只接受 http(s) 地址。
//
// etag / lastModified 传上次缓存值即可发起条件请求，服务端返回 304 时
// NotModified 为真，此时不必重新解析，直接用本地缓存。
func FetchRecommend(ctx context.Context, rawURL, etag, lastModified string) (RecommendResult, error) {
	var out RecommendResult
	res, err := fetchJSON(ctx, rawURL, etag, lastModified, maxRecommendBytes)
	if err != nil {
		return out, err
	}
	if res.notModified {
		out.NotModified = true
		return out, nil
	}
	feed, err := ParseRecommend(res.body)
	if err != nil {
		return out, err
	}
	out.Feed = feed
	out.ETag = res.etag
	out.LastModified = res.lastModified
	return out, nil
}

// ParseRecommend 解析推荐清单并做基本校验。
func ParseRecommend(body []byte) (RecommendFeed, error) {
	var raw recommendRaw
	if err := json.Unmarshal(body, &raw); err != nil {
		return RecommendFeed{}, fmt.Errorf("解析推荐清单失败: %w", err)
	}

	feed := RecommendFeed{
		Version:     strings.TrimSpace(raw.Version),
		UpdatedAt:   firstNonEmpty(raw.UpdatedAt, raw.UpdatedAt2),
		Title:       strings.TrimSpace(raw.Title),
		Description: strings.TrimSpace(raw.Description),
	}
	version, err := parseSchemaVersion(raw.SchemaVersion, raw.SchemaVersion2)
	if err != nil {
		return RecommendFeed{}, err
	}
	if version > recommendSchemaVersion {
		return RecommendFeed{}, fmt.Errorf("推荐清单版本 %d 高于当前支持版本 %d", version, recommendSchemaVersion)
	}
	if version == 0 {
		version = recommendSchemaVersion
	}
	feed.SchemaVersion = version

	if feed.UpdatedAt == "" {
		feed.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	cleaned := make([]RecommendSkill, 0, len(raw.Skills))
	seen := make(map[string]bool, len(raw.Skills))
	for _, item := range raw.Skills {
		item.Name = strings.TrimSpace(item.Name)
		item.Title = strings.TrimSpace(item.Title)
		item.Category = strings.TrimSpace(item.Category)
		item.Repo = strings.TrimSpace(item.Repo)
		item.Author = strings.TrimSpace(item.Author)
		item.Version = strings.TrimSpace(item.Version)
		item.Updated = strings.TrimSpace(item.Updated)
		item.Note = strings.TrimSpace(item.Note)
		item.InstallURL = strings.TrimSpace(item.InstallURL)
		if item.DisplayName() == "" {
			continue
		}
		if item.ID == "" {
			// 有 repo 时用 repo 做标识，比名称更稳定。
			if item.Repo != "" {
				item.ID = recommendSlug(strings.ReplaceAll(item.Repo, "/", "-"))
			} else {
				item.ID = recommendSlug(item.DisplayName())
			}
		}
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		cleaned = append(cleaned, item)
	}
	feed.Skills = cleaned
	return feed, nil
}

// parseSchemaVersion 接受数字或字符串形式的版本号，两套键名都认。
func parseSchemaVersion(values ...json.RawMessage) (int, error) {
	for _, raw := range values {
		text := strings.TrimSpace(string(raw))
		if text == "" || text == "null" {
			continue
		}
		text = strings.Trim(text, `"`)
		if text == "" {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(text, "%d", &n); err != nil {
			return 0, fmt.Errorf("推荐清单版本号无法识别: %s", text)
		}
		return n, nil
	}
	return 0, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// recommendSlug 生成稳定的条目标识，避免前端重复渲染同一条推荐。
func recommendSlug(name string) string {
	var out strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 0x7f:
			out.WriteRune(r)
			prevDash = false
		default:
			if !prevDash && out.Len() > 0 {
				out.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(out.String(), "-")
}
