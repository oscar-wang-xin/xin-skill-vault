// Package market 解析通用静态市场索引。v1 不绑定任何私有 API：
// 用户可以把任意兼容 index.json 加为市场源。
package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxIndexBytes = 8 << 20

// Item 是市场索引中的一条技能。
type Item struct {
	ID          string   `json:"id"`
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Version     string   `json:"version"`
	Author      string   `json:"author"`
	Source      string   `json:"source"`
	Repo        string   `json:"repo,omitempty"`
	Site        bool     `json:"site,omitempty"`
	Icon        string   `json:"icon"`
	DownloadURL string   `json:"downloadUrl"`
	Homepage    string   `json:"homepage"`
	Installs    int      `json:"installs"`
	Official    bool     `json:"official,omitempty"`
	Tags        []string `json:"tags"`
}

type document struct {
	Name   string `json:"name"`
	Skills []Item `json:"skills"`
	Data   []Item `json:"data"`
}

// FetchResult 是静态市场索引拉取结果；NotModified 表示 304。
type FetchResult struct {
	Items        []Item
	Source       string
	ETag         string
	LastModified string
	NotModified  bool
}

// Fetch 拉取并解析一个静态索引。只接受 http/https，响应上限 8 MB。
func Fetch(ctx context.Context, sourceURL string) ([]Item, string, error) {
	result, err := FetchWithMeta(ctx, sourceURL, "", "")
	if err != nil {
		return nil, "", err
	}
	return result.Items, result.Source, nil
}

// FetchWithMeta 支持 ETag / Last-Modified 条件请求。
func FetchWithMeta(ctx context.Context, sourceURL, etag, lastModified string) (FetchResult, error) {
	result := FetchResult{}
	parsed, err := url.Parse(sourceURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return result, fmt.Errorf("market index must use http or https")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	var resp *http.Response
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
		if err != nil {
			return result, err
		}
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		if lastModified != "" {
			req.Header.Set("If-Modified-Since", lastModified)
		}
		resp, err = client.Do(req)
		if err != nil {
			if attempt >= 2 {
				return result, fmt.Errorf("fetch market index: %w", err)
			}
		} else if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
			break
		} else if attempt >= 2 {
			defer resp.Body.Close()
			return result, fmt.Errorf("market index returned HTTP %d", resp.StatusCode)
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case <-time.After(time.Duration(300*(1<<attempt)) * time.Millisecond):
		}
	}
	defer resp.Body.Close()
	result.ETag = resp.Header.Get("ETag")
	result.LastModified = resp.Header.Get("Last-Modified")
	if result.ETag == "" {
		result.ETag = etag
	}
	if result.LastModified == "" {
		result.LastModified = lastModified
	}
	result.Source = parsed.Host
	if resp.StatusCode == http.StatusNotModified {
		result.NotModified = true
		return result, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return result, fmt.Errorf("market index returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIndexBytes+1))
	if err != nil {
		return result, fmt.Errorf("read market index: %w", err)
	}
	if len(body) > maxIndexBytes {
		return result, fmt.Errorf("market index exceeds 8 MB")
	}
	items, err := Parse(body)
	if err != nil {
		return result, err
	}
	result.Items = items
	if doc := parseSourceName(body); doc != "" {
		result.Source = doc
	}
	return result, nil
}

// Parse 支持 {"skills":[...]}、{"data":[...]} 与顶层数组三种写法。
func Parse(body []byte) ([]Item, error) {
	var doc document
	if err := json.Unmarshal(body, &doc); err != nil {
		var list []Item
		if err2 := json.Unmarshal(body, &list); err2 != nil {
			return nil, fmt.Errorf("parse market index: %w", err)
		}
		return normalize(list)
	}
	items := doc.Skills
	if len(items) == 0 {
		items = doc.Data
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("market index has no skills")
	}
	return normalize(items)
}

func parseSourceName(body []byte) string {
	var doc struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(body, &doc)
	return strings.TrimSpace(doc.Name)
}

func normalize(items []Item) ([]Item, error) {
	out := make([]Item, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		item.Slug = strings.TrimSpace(item.Slug)
		item.Name = strings.TrimSpace(item.Name)
		if item.Slug == "" {
			item.Slug = item.ID
		}
		if item.Name == "" {
			item.Name = item.Slug
		}
		if item.Slug == "" || item.Name == "" {
			return nil, fmt.Errorf("market item missing slug or name")
		}
		if seen[item.Slug] {
			continue
		}
		seen[item.Slug] = true
		if item.ID == "" {
			item.ID = item.Slug
		}
		if item.DownloadURL != "" {
			u, err := url.Parse(item.DownloadURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return nil, fmt.Errorf("invalid downloadUrl for %s", item.Slug)
			}
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("market index has no valid skills")
	}
	return out, nil
}
