package vault

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/config"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/market"
)

const promptTipsCacheFile = "prompt-tips.json"

// promptTipsCachePath 是本地技巧清单缓存，存放在应用数据目录下。
func (s *Service) promptTipsCachePath() string {
	return filepath.Join(s.paths.AppDir, promptTipsCacheFile)
}

// promptTipsURL 返回生效的技巧清单地址；留空用内置地址，填 off 关闭技巧页。
func (s *Service) promptTipsURL() string {
	raw := strings.TrimSpace(s.configSnapshot().PromptTipsURL)
	if raw == "" {
		return config.DefaultPromptTipsURL
	}
	if strings.EqualFold(raw, "off") {
		return ""
	}
	return raw
}

type promptTipsCache struct {
	Feed market.PromptTipFeed `json:"feed"`
	// ETag / LastModified 用于下一次条件请求，内容没变时服务端只回 304。
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
	FetchedAt    string `json:"fetchedAt"`
	Source       string `json:"source"`
}

// GetPromptTips 返回技巧清单。
//
// 每次打开都去问一次，但带上次的校验串：内容没变时只承担一次 304 的开销，
// 变了才真正下载。下载失败时退回缓存并标记离线。
func (s *Service) GetPromptTips(req ipc.MarketListRequest) (ipc.PromptTipFeedDTO, error) {
	s.beginOp()
	defer s.endOp()
	rawURL := s.promptTipsURL()
	if rawURL == "" {
		return ipc.PromptTipFeedDTO{Tips: []ipc.PromptTipDTO{}},
			ipc.NewError(ipc.CodeUnsupported, "技巧清单已关闭")
	}

	cachePath := s.promptTipsCachePath()
	cached, hasCache := loadPromptTipsCache(cachePath)
	// 缓存来自另一个地址时既不能复用，也不能拿它的校验串去问。
	if hasCache && cached.Source != rawURL {
		hasCache = false
	}

	var etag, lastModified string
	if hasCache {
		etag, lastModified = cached.ETag, cached.LastModified
	}

	result, err := market.FetchPromptTips(context.Background(), rawURL, etag, lastModified)
	if err == nil && result.NotModified && hasCache {
		cached.FetchedAt = time.Now().UTC().Format(time.RFC3339)
		return s.promptTipsDTO(cached, true, false, ""), nil
	}
	feed := result.Feed
	if err != nil {
		if hasCache {
			return s.promptTipsDTO(cached, true, true, err.Error()), nil
		}
		return ipc.PromptTipFeedDTO{Tips: []ipc.PromptTipDTO{}},
			ipc.Wrap(ipc.CodeDownload, "下载技巧清单失败", err)
	}

	entry := promptTipsCache{
		Feed:         feed,
		ETag:         result.ETag,
		LastModified: result.LastModified,
		FetchedAt:    time.Now().UTC().Format(time.RFC3339),
		Source:       rawURL,
	}
	if err := writePromptTipsCache(cachePath, entry); err != nil {
		// 缓存写失败不影响本次展示。
		slog.Warn("write prompt tips cache failed", "error", err)
	}
	return s.promptTipsDTO(entry, false, false, ""), nil
}

// promptTipsDTO 把缓存条目转成前端 DTO，并标出「我的」里已有的条目。
func (s *Service) promptTipsDTO(entry promptTipsCache, fromCache, stale bool, errText string) ipc.PromptTipFeedDTO {
	out := ipc.PromptTipFeedDTO{
		SchemaVersion: entry.Feed.SchemaVersion,
		UpdatedAt:     entry.Feed.UpdatedAt,
		Tips:          make([]ipc.PromptTipDTO, 0, len(entry.Feed.Tips)),
		FetchedAt:     entry.FetchedAt,
		FromCache:     fromCache,
		Stale:         stale,
		Error:         errText,
	}
	added := s.promptSourceIndex()
	for _, tip := range entry.Feed.Tips {
		out.Tips = append(out.Tips, ipc.PromptTipDTO{
			ID:        tip.ID,
			Title:     tip.Title,
			Category:  tip.Category,
			Summary:   tip.Summary,
			Content:   tip.Content,
			Source:    tip.Source,
			Preview:   market.SanitizePreviewField(tip.Preview),
			CreatedAt: tip.CreatedAt,
			AddedID:   added[tip.ID],
		})
	}
	return out
}

// promptSourceIndex 返回「技巧 ID → 我的提示词 ID」的映射。
//
// 依据是提示词文件 frontmatter 里的 source_tip_id，所以外部移动文件后依然成立。
func (s *Service) promptSourceIndex() map[string]string {
	out := map[string]string{}
	if s.conn == nil {
		return out
	}
	rows, err := s.conn.Query("SELECT id, COALESCE(source_tip_id,'') FROM prompts WHERE COALESCE(source_tip_id,'') <> ''")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var promptID, tipID string
		if err := rows.Scan(&promptID, &tipID); err != nil {
			continue
		}
		if tipID != "" {
			out[tipID] = promptID
		}
	}
	if err := rows.Err(); err != nil {
		// 这个索引只用于「这条技巧是否已经加过」的判断，读失败时用已读到的
		// 部分继续，不阻断调用方，但必须留下日志。
		slog.Warn("prompt source index incomplete", "error", err)
	}
	return out
}

// AddPromptTip 把一条技巧写进「我的提示词」，分类不存在时自动创建。
func (s *Service) AddPromptTip(req ipc.AddPromptTipRequest) (ipc.PromptDTO, error) {
	var out ipc.PromptDTO
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	if title == "" || content == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "标题和内容都不能为空")
	}
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "未分类"
	}
	tipID := strings.TrimSpace(req.SourceTipID)

	// 同一条技巧重复加入时直接返回已有条目，避免产生重复副本。
	if tipID != "" {
		if existing := s.promptSourceIndex()[tipID]; existing != "" {
			list, err := s.ListPrompts()
			if err == nil {
				for _, p := range list {
					if p.ID == existing {
						return p, nil
					}
				}
			}
		}
	}

	out, err := s.CreatePrompt(ipc.CreatePromptRequest{
		Title:    title,
		Category: category,
		Body:     content,
	})
	if err != nil {
		return out, err
	}
	if tipID != "" {
		if err := s.setPromptSourceTip(out.ID, tipID); err != nil {
			// 标记失败不影响提示词本身，只在下次显示时退化为「未加入」。
			slog.Warn("tag prompt source failed", "error", err)
		}
	}
	return out, nil
}

// setPromptSourceTip 记录某条提示词来自哪条远程技巧。
//
// 只更新索引表的一列，不动文件正文，也不改变文件内容哈希。
func (s *Service) setPromptSourceTip(promptID, tipID string) error {
	if s.conn == nil {
		return nil
	}
	if _, err := s.conn.Exec("UPDATE prompts SET source_tip_id = ? WHERE id = ?", tipID, promptID); err != nil {
		return ipc.Wrap(ipc.CodeDB, "记录提示词来源失败", err)
	}
	return nil
}

// loadPromptTipsCache 读取本地技巧清单缓存。
func loadPromptTipsCache(path string) (promptTipsCache, bool) {
	var entry promptTipsCache
	raw, err := os.ReadFile(path)
	if err != nil {
		return entry, false
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return entry, false
	}
	if entry.Source == "" || len(entry.Feed.Tips) == 0 {
		return entry, false
	}
	return entry, true
}

// writePromptTipsCache 写入技巧清单缓存。
func writePromptTipsCache(path string, entry promptTipsCache) error {
	return writeJSONCache(path, entry)
}
