// 推荐清单：一份可远程更新的静态 JSON，列出精选 Skill 与推荐理由。
package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	SchemaVersion int              `json:"schemaVersion"`
	Version       string           `json:"version"`
	UpdatedAt     string           `json:"updatedAt"`
	Title         string           `json:"title,omitempty"`
	Description   string           `json:"description,omitempty"`
	Skills        []RecommendSkill `json:"skills"`
}

// RecommendSkill 是一条推荐。
type RecommendSkill struct {
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name"`
	Title    string   `json:"title,omitempty"`
	Summary  string   `json:"summary,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	URL      string   `json:"url,omitempty"`
	Homepage string   `json:"homepage,omitempty"`
	Version  string   `json:"version,omitempty"`
	Author   string   `json:"author,omitempty"`
	Updated  string   `json:"updatedAt,omitempty"`
}

// DisplayName 返回清单里的标题：优先 title，其次 name。
func (s RecommendSkill) DisplayName() string {
	if strings.TrimSpace(s.Title) != "" {
		return strings.TrimSpace(s.Title)
	}
	return strings.TrimSpace(s.Name)
}

// FetchRecommend 下载并解析推荐清单；只接受 http(s) 地址。
func FetchRecommend(ctx context.Context, rawURL string) (RecommendFeed, error) {
	var feed RecommendFeed
	parsed := strings.TrimSpace(rawURL)
	if parsed == "" {
		return feed, fmt.Errorf("缺少推荐清单地址")
	}
	lower := strings.ToLower(parsed)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
		return feed, fmt.Errorf("推荐清单地址必须是 HTTP(S)")
	}

	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, parsed, nil)
	if err != nil {
		return feed, fmt.Errorf("创建推荐清单请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return feed, fmt.Errorf("下载推荐清单失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return feed, fmt.Errorf("推荐清单返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRecommendBytes))
	if err != nil {
		return feed, fmt.Errorf("读取推荐清单失败: %w", err)
	}
	return ParseRecommend(body)
}

// ParseRecommend 解析推荐清单并做基本校验。
func ParseRecommend(body []byte) (RecommendFeed, error) {
	var feed RecommendFeed
	if err := json.Unmarshal(body, &feed); err != nil {
		return feed, fmt.Errorf("解析推荐清单失败: %w", err)
	}
	if feed.SchemaVersion > recommendSchemaVersion {
		return feed, fmt.Errorf("推荐清单版本 %d 高于当前支持版本 %d", feed.SchemaVersion, recommendSchemaVersion)
	}
	if feed.SchemaVersion == 0 {
		feed.SchemaVersion = recommendSchemaVersion
	}
	if strings.TrimSpace(feed.UpdatedAt) == "" {
		feed.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	cleaned := make([]RecommendSkill, 0, len(feed.Skills))
	for _, item := range feed.Skills {
		item.Name = strings.TrimSpace(item.Name)
		item.Title = strings.TrimSpace(item.Title)
		item.URL = strings.TrimSpace(item.URL)
		if item.DisplayName() == "" {
			continue
		}
		if item.ID == "" {
			item.ID = recommendSlug(item.DisplayName())
		}
		cleaned = append(cleaned, item)
	}
	feed.Skills = cleaned
	return feed, nil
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
