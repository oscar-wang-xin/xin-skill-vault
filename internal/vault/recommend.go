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

const recommendCacheFile = "recommend.json"

// firstNonEmptyText 返回第一个非空白字符串，用于在简介字段之间兜底。
func firstNonEmptyText(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// recommendCachePath 是本地推荐清单缓存，存放在应用数据目录下。
func (s *Service) recommendCachePath() string {
	return filepath.Join(s.paths.AppDir, recommendCacheFile)
}

// recommendURL 返回生效的推荐清单地址。
//
// 配置为空时回落到内置清单，老版本升级上来的用户打开推荐页就有内容；
// 想彻底关掉推荐页签，把地址设成 "off" 即可。
func (s *Service) recommendURL() string {
	raw := strings.TrimSpace(s.configSnapshot().RecommendURL)
	if raw == "" {
		return config.DefaultRecommendURL
	}
	if strings.EqualFold(raw, "off") {
		return ""
	}
	return raw
}

type recommendCache struct {
	Feed market.RecommendFeed `json:"feed"`
	// ETag / LastModified 用于下一次条件请求，内容没变时服务端只回 304。
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
	FetchedAt    string `json:"fetchedAt"`
	Source       string `json:"source"`
}

// GetRecommendations 返回推荐清单。
//
// 每次打开都去问一次，但带上次的校验串：内容没变时只承担一次 304 的开销，
// 变了才真正下载。下载失败时退回缓存并带上错误说明，页面仍可展示上次内容。
func (s *Service) GetRecommendations(req ipc.MarketListRequest) (ipc.RecommendFeedDTO, error) {
	s.beginOp()
	defer s.endOp()
	rawURL := s.recommendURL()
	if rawURL == "" {
		return ipc.RecommendFeedDTO{Skills: []ipc.RecommendSkillDTO{}},
			ipc.NewError(ipc.CodeUnsupported, "还没有配置推荐清单地址")
	}

	cachePath := s.recommendCachePath()
	cached, _, hasCache := loadRecommendCache(cachePath)
	// 缓存来自另一个地址时不能直接复用，也不能拿它的校验串去问。
	if hasCache && cached.Source != rawURL {
		hasCache = false
	}

	var etag, lastModified string
	if hasCache {
		etag, lastModified = cached.ETag, cached.LastModified
	}

	result, err := market.FetchRecommend(context.Background(), rawURL, etag, lastModified)
	if err == nil && result.NotModified && hasCache {
		// 内容未变：直接复用缓存，但仍更新获取时间，供页面显示「获取于」。
		cached.FetchedAt = time.Now().UTC().Format(time.RFC3339)
		return s.recommendDTO(cached, true, false, ""), nil
	}
	feed := result.Feed
	if err != nil {
		if hasCache {
			return s.recommendDTO(cached, true, true, err.Error()), nil
		}
		return ipc.RecommendFeedDTO{Skills: []ipc.RecommendSkillDTO{}}, ipc.Wrap(ipc.CodeDownload, "下载推荐清单失败", err)
	}

	entry := recommendCache{
		Feed:         feed,
		ETag:         result.ETag,
		LastModified: result.LastModified,
		FetchedAt:    time.Now().UTC().Format(time.RFC3339),
		Source:       rawURL,
	}
	if err := writeRecommendCache(cachePath, entry); err != nil {
		// 缓存写失败不影响本次展示。
		slog.Warn("write recommend cache failed", "error", err)
	}
	return s.recommendDTO(entry, false, false, ""), nil
}

// recommendDTO 把缓存条目转成前端 DTO，并标出已安装的条目。
func (s *Service) recommendDTO(entry recommendCache, fromCache, stale bool, errText string) ipc.RecommendFeedDTO {
	out := ipc.RecommendFeedDTO{
		SchemaVersion: entry.Feed.SchemaVersion,
		Version:       entry.Feed.Version,
		UpdatedAt:     entry.Feed.UpdatedAt,
		Title:         entry.Feed.Title,
		Description:   entry.Feed.Description,
		Skills:        make([]ipc.RecommendSkillDTO, 0, len(entry.Feed.Skills)),
		FetchedAt:     entry.FetchedAt,
		FromCache:     fromCache,
		Stale:         stale,
		Error:         errText,
	}
	installed := s.installedSkillIndex()
	for _, skill := range entry.Feed.Skills {
		item := ipc.RecommendSkillDTO{
			ID:          skill.ID,
			Name:        skill.Name,
			Title:       skill.DisplayName(),
			Category:    skill.Category,
			Summary:     firstNonEmptyText(skill.Summary, skill.Description),
			Description: skill.Description,
			Note:        skill.Note,
			Reason:      skill.Reason,
			Tags:        append([]string{}, skill.Tags...),
			URL:         skill.URL,
			Homepage:    skill.Homepage,
			Version:     skill.Version,
			Author:      skill.Author,
			Repo:        skill.Repo,
			Stars:       skill.Stars,
			Downloads:   skill.DownloadCount(),
			InstallURL:  skill.InstallSource(),
			CreatedAt:   skill.Created,
			UpdatedAt:   skill.Updated,
		}
		if id := installed[strings.ToLower(skill.DisplayName())]; id != "" {
			item.InstalledID = id
		} else if id := installed[strings.ToLower(skill.Name)]; id != "" {
			item.InstalledID = id
		}
		out.Skills = append(out.Skills, item)
	}
	return out
}

// installedSkillIndex 返回 slug/name → 技能 ID 的映射，用于标记已安装。
func (s *Service) installedSkillIndex() map[string]string {
	index := map[string]string{}
	if s.conn == nil {
		return index
	}
	rows, err := s.conn.Query("SELECT id, slug, name FROM skills")
	if err != nil {
		return index
	}
	defer rows.Close()
	for rows.Next() {
		var id, slug, name string
		if err := rows.Scan(&id, &slug, &name); err != nil {
			continue
		}
		if slug != "" {
			index[strings.ToLower(slug)] = id
		}
		if name != "" {
			index[strings.ToLower(name)] = id
		}
	}
	if err := rows.Err(); err != nil {
		// 半张索引会让已安装的技能被当成「未安装」，记日志便于排查。
		slog.Warn("installed skill index incomplete", "error", err)
	}
	return index
}

func loadRecommendCache(path string) (recommendCache, time.Duration, bool) {
	var cache recommendCache
	info, err := os.Stat(path)
	if err != nil {
		return cache, 0, false
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &cache) != nil || len(cache.Feed.Skills) == 0 {
		return cache, 0, false
	}
	return cache, time.Since(info.ModTime()), true
}

func writeRecommendCache(path string, entry recommendCache) error {
	return writeJSONCache(path, entry)
}
