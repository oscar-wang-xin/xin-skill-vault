package vault

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/ipc"
	"xinskillvault/internal/market"
)

const (
	recommendCacheFile = "recommend.json"
	// recommendStaleAfter 之后仍可显示，但会标记为过期并尝试刷新。
	recommendStaleAfter = 24 * time.Hour
)

// recommendCachePath 是本地推荐清单缓存，存放在应用数据目录下。
func (s *Service) recommendCachePath() string {
	return filepath.Join(s.paths.AppDir, recommendCacheFile)
}

// recommendURL 读取用户配置的推荐清单地址。
func (s *Service) recommendURL() string {
	return strings.TrimSpace(s.configSnapshot().RecommendURL)
}

type recommendCache struct {
	Feed      market.RecommendFeed `json:"feed"`
	FetchedAt string               `json:"fetchedAt"`
	Source    string               `json:"source"`
}

// GetRecommendations 返回推荐清单：优先本地缓存，过期或强制刷新时下载。
// 下载失败时退回缓存并带上错误说明，页面仍可展示上次内容。
func (s *Service) GetRecommendations(req ipc.MarketListRequest) (ipc.RecommendFeedDTO, error) {
	s.beginOp()
	defer s.endOp()
	rawURL := s.recommendURL()
	if rawURL == "" {
		return ipc.RecommendFeedDTO{Skills: []ipc.RecommendSkillDTO{}},
			ipc.NewError(ipc.CodeUnsupported, "还没有配置推荐清单地址")
	}

	cachePath := s.recommendCachePath()
	cached, cacheAge, hasCache := loadRecommendCache(cachePath)
	// 缓存来自另一个地址时不能直接用。
	if hasCache && cached.Source != rawURL {
		hasCache = false
	}

	if hasCache && !req.Refresh && cacheAge <= recommendStaleAfter {
		return s.recommendDTO(cached, true, false, ""), nil
	}

	feed, err := market.FetchRecommend(context.Background(), rawURL)
	if err != nil {
		if hasCache {
			return s.recommendDTO(cached, true, true, err.Error()), nil
		}
		return ipc.RecommendFeedDTO{Skills: []ipc.RecommendSkillDTO{}}, ipc.Wrap(ipc.CodeDownload, "下载推荐清单失败", err)
	}

	entry := recommendCache{Feed: feed, FetchedAt: time.Now().UTC().Format(time.RFC3339), Source: rawURL}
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
			ID:        skill.ID,
			Name:      skill.Name,
			Title:     skill.DisplayName(),
			Summary:   skill.Summary,
			Reason:    skill.Reason,
			Tags:      append([]string{}, skill.Tags...),
			URL:       skill.URL,
			Homepage:  skill.Homepage,
			Version:   skill.Version,
			Author:    skill.Author,
			UpdatedAt: skill.Updated,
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
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
