// 提示词技巧清单：一份可远程更新的静态 JSON，列出可一键加入「我的提示词」的技巧。
//
// 字段使用 snake_case，与发布端保持一致的线上格式；解析时兼容早期写法。
package market

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
)

const (
	maxPromptTipsBytes = 8 << 20
	// promptTipsSchemaVersion 是当前支持的技巧清单格式版本。
	promptTipsSchemaVersion = 1
)

// PromptTipFeed 是技巧清单文件的结构。
type PromptTipFeed struct {
	SchemaVersion int         `json:"-"`
	UpdatedAt     string      `json:"updated_at,omitempty"`
	Tips          []PromptTip `json:"prompts"`
}

// PromptTip 是一条提示词技巧。
type PromptTip struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Summary   string `json:"summary,omitempty"`
	Content   string `json:"content"`
	Source    string `json:"source,omitempty"`
	Preview   string `json:"preview,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

type promptTipRaw struct {
	SchemaVersion  json.RawMessage `json:"schema_version"`
	SchemaVersion2 json.RawMessage `json:"schemaVersion"`
	UpdatedAt      string          `json:"updated_at"`
	UpdatedAt2     string          `json:"updatedAt"`
	Tips           []PromptTip     `json:"prompts"`
	Tips2          []PromptTip     `json:"skills"`
}

// PromptTipsResult 是一次抓取的结果：未变化时 Feed 为空，调用方应复用缓存。
type PromptTipsResult struct {
	Feed         PromptTipFeed
	NotModified  bool
	ETag         string
	LastModified string
}

// FetchPromptTips 下载并解析技巧清单；只接受 http(s) 地址。
//
// 传入上次缓存的校验串即可发起条件请求，服务端返回 304 时 NotModified 为真。
func FetchPromptTips(ctx context.Context, rawURL, etag, lastModified string) (PromptTipsResult, error) {
	var out PromptTipsResult
	res, err := fetchJSON(ctx, rawURL, etag, lastModified, maxPromptTipsBytes)
	if err != nil {
		return out, err
	}
	if res.notModified {
		out.NotModified = true
		return out, nil
	}
	feed, err := ParsePromptTips(res.body)
	if err != nil {
		return out, err
	}
	out.Feed = feed
	out.ETag = res.etag
	out.LastModified = res.lastModified
	return out, nil
}

// ParsePromptTips 解析技巧清单并做基本校验。
func ParsePromptTips(body []byte) (PromptTipFeed, error) {
	var raw promptTipRaw
	if err := json.Unmarshal(body, &raw); err != nil {
		return PromptTipFeed{}, fmt.Errorf("解析技巧清单失败: %w", err)
	}

	feed := PromptTipFeed{
		UpdatedAt: firstNonEmpty(raw.UpdatedAt, raw.UpdatedAt2),
	}
	version, err := parseSchemaVersion(raw.SchemaVersion, raw.SchemaVersion2)
	if err != nil {
		return PromptTipFeed{}, err
	}
	if version > promptTipsSchemaVersion {
		return PromptTipFeed{}, fmt.Errorf("技巧清单版本 %d 高于当前支持版本 %d", version, promptTipsSchemaVersion)
	}
	if version == 0 {
		version = promptTipsSchemaVersion
	}
	feed.SchemaVersion = version
	if feed.UpdatedAt == "" {
		feed.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	items := raw.Tips
	if len(items) == 0 {
		items = raw.Tips2
	}

	cleaned := make([]PromptTip, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, tip := range items {
		tip.ID = strings.TrimSpace(tip.ID)
		tip.Title = strings.TrimSpace(tip.Title)
		tip.Category = strings.TrimSpace(tip.Category)
		tip.Content = strings.TrimSpace(tip.Content)
		tip.Summary = strings.TrimSpace(tip.Summary)
		tip.Preview = SanitizePreviewField(tip.Preview)
		// 标题与正文都缺的条目没有加入价值，直接丢弃。
		if tip.Title == "" || tip.Content == "" {
			continue
		}
		if tip.ID == "" {
			tip.ID = recommendSlug(tip.Title)
		}
		if seen[tip.ID] {
			continue
		}
		seen[tip.ID] = true
		cleaned = append(cleaned, tip)
	}
	feed.Tips = cleaned
	return feed, nil
}

var (
	previewDangerousTag = regexp.MustCompile("(?i)<\\s*(script|foreignObject|iframe|embed|object)\\b")
	// 属性名前可以是空白，也可以是 `/`（`<svg/onload=…>` 这种写法 XML 合法、浏览器也认）。
	previewEventHandler  = regexp.MustCompile("(?i)[\\s/]on[a-z]+\\s*=")
	previewJavascriptURL = regexp.MustCompile("(?i)javascript\\s*:")
)

// SanitizePreviewField 对远程清单里的 preview 做保守清洗。
//
// preview 会在前端当 HTML 渲染（内联 SVG）或当图片地址用；清单来自远程、用户还能自配来源，
// 不能信。只认 <svg 开头的内联 SVG、http(s) 图片地址、data:image；可疑内容
// （脚本标签 / 事件属性 / javascript: 协议，含 HTML 实体编码过的）整段丢弃。
func SanitizePreviewField(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if !(strings.HasPrefix(lower, "<svg") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "//") ||
		strings.HasPrefix(lower, "data:image/")) {
		return ""
	}
	decoded := html.UnescapeString(s)
	if previewDangerousTag.MatchString(s) || previewEventHandler.MatchString(s) || previewJavascriptURL.MatchString(s) ||
		previewDangerousTag.MatchString(decoded) || previewEventHandler.MatchString(decoded) || previewJavascriptURL.MatchString(decoded) {
		return ""
	}
	return s
}
