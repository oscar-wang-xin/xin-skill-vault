// 远程 JSON 清单的条件请求：靠 ETag / Last-Modified 判断内容是否变化。
//
// 客户端先发一次普通请求拿到校验串并缓存；之后每次只带校验串询问，
// 服务端没变就回 304，响应体为空，省掉全部内容传输。
// 这样发布端更新后立刻可见，同时不会因为「每次打开都全量下载」压垮源站。
package market

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// conditionalResult 是一次条件请求的结果。
type conditionalResult struct {
	// notModified 为真表示服务端确认内容未变，此时 body 为空，调用方复用缓存。
	notModified  bool
	body         []byte
	etag         string
	lastModified string
}

// fetchJSON 发起一次条件请求。
//
// etag / lastModified 来自上次缓存，为空时就是普通请求。
// notModified 为真时 body 为空，调用方应直接复用缓存内容。
func fetchJSON(ctx context.Context, rawURL, etag, lastModified string, limit int64) (conditionalResult, error) {
	var out conditionalResult
	parsed := strings.TrimSpace(rawURL)
	if parsed == "" {
		return out, fmt.Errorf("缺少清单地址")
	}
	lower := strings.ToLower(parsed)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
		return out, fmt.Errorf("清单地址必须是 HTTP(S)")
	}

	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, parsed, nil)
	if err != nil {
		return out, fmt.Errorf("创建清单请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "xin-skill-vault")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if lastModified != "" {
		req.Header.Set("If-Modified-Since", lastModified)
	}

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return out, fmt.Errorf("下载清单失败: %w", err)
	}
	defer resp.Body.Close()

	// 304 表示内容未变；此时不读 body，也没有新的校验串要存。
	if resp.StatusCode == http.StatusNotModified {
		out.notModified = true
		return out, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("清单返回 HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return out, fmt.Errorf("读取清单失败: %w", err)
	}
	out.body = body
	out.etag = strings.TrimSpace(resp.Header.Get("ETag"))
	out.lastModified = strings.TrimSpace(resp.Header.Get("Last-Modified"))
	return out, nil
}
