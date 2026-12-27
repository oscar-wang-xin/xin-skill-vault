package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"xinskillvault/internal/config"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/market"
)

const (
	marketCacheTTL      = 6 * time.Hour
	marketCacheStaleMax = 30 * 24 * time.Hour
)

type marketCache struct {
	FetchedAt    string        `json:"fetchedAt"`
	Source       string        `json:"source"`
	ETag         string        `json:"etag,omitempty"`
	LastModified string        `json:"lastModified,omitempty"`
	Items        []market.Item `json:"items"`
}

// marketAboutCacheEntry 是 skills.sh 详情页的本地缓存。
type marketAboutCacheEntry struct {
	Description string `json:"description"`
	Installs    int    `json:"installs,omitempty"`
	Stars       int    `json:"stars,omitempty"`
	At          int64  `json:"at"`
}

const marketAboutTTL = 30 * 24 * time.Hour

func marketAboutCachePath(appDir string) string {
	return filepath.Join(appDir, "cache", "market-about.json")
}

func loadMarketAboutCache(appDir string) map[string]marketAboutCacheEntry {
	out := map[string]marketAboutCacheEntry{}
	data, err := os.ReadFile(marketAboutCachePath(appDir))
	if err != nil || json.Unmarshal(data, &out) != nil {
		return map[string]marketAboutCacheEntry{}
	}
	return out
}

func saveMarketAboutCache(appDir string, entries map[string]marketAboutCacheEntry) {
	path := marketAboutCachePath(appDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// GetMarketDetails 批量读取 skills.sh 技能详情；只抓缓存中没有的地址。
// 详情页的 meta description 比直接下载 SKILL.md 更稳定，适合作为列表补充信息。
func (s *Service) GetMarketDetails(req ipc.MarketDetailRequest) (ipc.MarketDetailResult, error) {
	return s.getMarketDetails(context.Background(), req.URLs, marketAboutTTL, 0)
}

// getMarketDetails 是详情读取的内部实现；maxAge 控制缓存年龄，limit > 0 时只刷新最旧的一批。
func (s *Service) getMarketDetails(ctx context.Context, rawURLs []string, maxAge time.Duration, limit int) (ipc.MarketDetailResult, error) {
	result := ipc.MarketDetailResult{Items: []ipc.MarketDetailDTO{}}
	seen := map[string]bool{}
	urls := make([]string, 0, len(rawURLs))
	for _, raw := range rawURLs {
		url := strings.TrimSpace(raw)
		if url == "" || seen[url] || !market.IsSkillsShDetailURL(url) {
			continue
		}
		seen[url] = true
		urls = append(urls, url)
	}
	if len(urls) == 0 {
		return result, nil
	}

	now := time.Now()
	s.marketMu.Lock()
	if s.marketAbout == nil {
		s.marketAbout = loadMarketAboutCache(s.paths.AppDir)
	}
	cached := make(map[string]marketAboutCacheEntry, len(urls))
	missing := make([]string, 0, len(urls))
	for _, url := range urls {
		entry, ok := s.marketAbout[url]
		if ok && now.Sub(time.Unix(entry.At, 0)) <= maxAge {
			cached[url] = entry
			continue
		}
		missing = append(missing, url)
	}
	if limit > 0 && len(missing) > limit {
		sort.SliceStable(missing, func(i, j int) bool {
			return s.marketAbout[missing[i]].At < s.marketAbout[missing[j]].At
		})
		missing = missing[:limit]
	}
	s.marketMu.Unlock()

	fetched := make(map[string]market.Detail, len(missing))
	if len(missing) > 0 {
		fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		type detailResult struct {
			url    string
			detail market.Detail
		}
		jobs := make(chan string)
		results := make(chan detailResult, len(missing))
		var wg sync.WaitGroup
		workers := 6
		if len(missing) < workers {
			workers = len(missing)
		}
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for url := range jobs {
					detail, err := market.FetchDetail(fetchCtx, url)
					if err == nil {
						results <- detailResult{url: url, detail: detail}
					}
				}
			}()
		}
		go func() {
			defer close(jobs)
			for _, url := range missing {
				select {
				case <-fetchCtx.Done():
					return
				case jobs <- url:
				}
			}
		}()
		go func() {
			wg.Wait()
			close(results)
		}()
		for item := range results {
			fetched[item.url] = item.detail
		}

		if len(fetched) > 0 {
			s.marketMu.Lock()
			if s.marketAbout == nil {
				s.marketAbout = loadMarketAboutCache(s.paths.AppDir)
			}
			for url, detail := range fetched {
				s.marketAbout[url] = marketAboutCacheEntry{
					Description: detail.Description,
					Installs:    detail.Installs,
					Stars:       detail.Stars,
					At:          now.Unix(),
				}
			}
			saveMarketAboutCache(s.paths.AppDir, s.marketAbout)
			s.marketMu.Unlock()
		}
	}

	for _, url := range urls {
		if entry, ok := cached[url]; ok {
			result.Items = append(result.Items, ipc.MarketDetailDTO{
				URL: url, Description: entry.Description, Installs: entry.Installs, Stars: entry.Stars,
			})
			continue
		}
		if detail, ok := fetched[url]; ok {
			result.Items = append(result.Items, ipc.MarketDetailDTO{
				URL: url, Description: detail.Description, Installs: detail.Installs, Stars: detail.Stars,
			})
		}
	}
	return result, nil
}

// ListMarket 拉取静态市场索引；6 小时内走缓存，网络失败时回退旧缓存。
func (s *Service) ListMarket(req ipc.MarketListRequest) (ipc.MarketListResult, error) {
	return s.listMarket(context.Background(), req, true)
}

func (s *Service) listMarket(ctx context.Context, req ipc.MarketListRequest, touch bool) (ipc.MarketListResult, error) {
	result := ipc.MarketListResult{Items: []ipc.MarketItemDTO{}}
	url := strings.TrimSpace(req.SourceURL)
	if url == "" {
		return result, ipc.NewError(ipc.CodeInvalidArg, "缺少市场索引地址")
	}
	if market.IsSkillsShURL(url) {
		return s.listSkillsShMarket(ctx, req, touch)
	}
	cachePath := s.marketCachePath(url)

	cached, cachedAge, hasCache := loadMarketCache(cachePath)
	if !req.Refresh && hasCache {
		result = s.toMarketResult(cached, req)
		result.Cached = true
		result.Stale = cachedAge > marketCacheTTL
		if touch {
			s.touchMarketSource(url, cached.FetchedAt)
		}
		return result, nil
	}

	fetchCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	fetched, err := market.FetchWithMeta(fetchCtx, url, cached.ETag, cached.LastModified)
	if err != nil {
		if hasCache {
			result = s.toMarketResult(cached, req)
			result.Cached = true
			result.Stale = true
			result.Error = err.Error()
			return result, nil
		}
		return result, ipc.Wrap(ipc.CodeDownload, "拉取市场索引失败", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if fetched.NotModified && hasCache {
		cached.FetchedAt = now
		if touch {
			s.touchMarketSource(url, now)
		}
		if data, marshalErr := json.Marshal(cached); marshalErr == nil {
			writeMarketCache(cachePath, data)
		}
		result = s.toMarketResult(cached, req)
		result.Cached = true
		return result, nil
	}
	cache := marketCache{FetchedAt: now, Source: fetched.Source, ETag: fetched.ETag, LastModified: fetched.LastModified, Items: fetched.Items}
	if touch {
		s.touchMarketSource(url, now)
	}
	if data, err := json.Marshal(cache); err == nil {
		writeMarketCache(cachePath, data)
	}
	return s.toMarketResult(cache, req), nil
}

// listSkillsShMarket 走 skills.sh 的公开搜索与首页榜单；搜索失败时回退热门缓存。
func (s *Service) listSkillsShMarket(ctx context.Context, req ipc.MarketListRequest, touch bool) (ipc.MarketListResult, error) {
	result := ipc.MarketListResult{Items: []ipc.MarketItemDTO{}}
	cachePath := s.marketCachePath(req.SourceURL)
	now := time.Now().UTC().Format(time.RFC3339)

	if !req.Refresh && strings.TrimSpace(req.Query) == "" {
		if cached, age, ok := loadMarketCache(cachePath); ok {
			result = s.toMarketResult(cached, req)
			result.Cached = true
			result.Stale = age > marketCacheTTL
			if touch {
				s.touchMarketSource(req.SourceURL, cached.FetchedAt)
			}
			return result, nil
		}
	}

	fetchCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if strings.TrimSpace(req.Query) != "" {
		items, err := market.SearchSkillsSh(fetchCtx, req.Query, req.Limit)
		if err == nil && len(items) > 0 {
			if touch {
				s.touchMarketSource(req.SourceURL, now)
			}
			return s.toMarketResult(marketCache{FetchedAt: now, Source: "skills.sh", Items: items}, req), nil
		}
		if cached, ok := readMarketCacheStale(cachePath); ok {
			result = s.toMarketResult(cached, req)
			result.Cached = true
			result.Stale = true
			if err != nil {
				result.Error = err.Error()
			}
			return result, nil
		}
		if err != nil {
			return result, ipc.Wrap(ipc.CodeDownload, "搜索 skills.sh 失败", err)
		}
		return result, nil
	}

	items, err := market.PopularSkillsSh(fetchCtx)
	if err != nil {
		if cached, ok := readMarketCacheStale(cachePath); ok {
			result = s.toMarketResult(cached, req)
			result.Cached = true
			result.Stale = true
			result.Error = err.Error()
			return result, nil
		}
		return result, ipc.Wrap(ipc.CodeDownload, "拉取 skills.sh 榜单失败", err)
	}
	cache := marketCache{FetchedAt: now, Source: "skills.sh", Items: items}
	if touch {
		s.touchMarketSource(req.SourceURL, now)
	}
	if data, err := json.Marshal(cache); err == nil {
		writeMarketCache(cachePath, data)
	}
	return s.toMarketResult(cache, req), nil
}

// touchMarketSource 记录某个市场源最近一次同步时间。
//
// 直接在 s.cfg 上改再保存：configSnapshot 返回的是副本，改副本、存原值
// 会让这个时间永远停在旧值（设置页因此一直显示「尚未同步」）。
func (s *Service) touchMarketSource(sourceURL, fetchedAt string) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	for i := range s.cfg.MarketSources {
		if strings.TrimSpace(s.cfg.MarketSources[i].URL) != strings.TrimSpace(sourceURL) {
			continue
		}
		if s.cfg.MarketSources[i].LastSync == fetchedAt {
			return
		}
		s.cfg.MarketSources[i].LastSync = fetchedAt
		if err := config.Save(s.paths.ConfigFile, s.cfg); err != nil {
			slog.Warn("save market source lastSync failed", "error", err)
		}
		return
	}
}

func (s *Service) marketCachePath(sourceURL string) string {
	sum := sha256.Sum256([]byte(sourceURL))
	return filepath.Join(s.paths.AppDir, "cache", "market", hex.EncodeToString(sum[:8])+".json")
}

func writeMarketCache(path string, data []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func loadMarketCache(path string) (marketCache, time.Duration, bool) {
	var cache marketCache
	info, err := os.Stat(path)
	if err != nil {
		return cache, 0, false
	}
	age := time.Since(info.ModTime())
	if age > marketCacheStaleMax {
		return cache, 0, false
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &cache) != nil || len(cache.Items) == 0 {
		return cache, 0, false
	}
	return cache, age, true
}

func readMarketCache(path string) (marketCache, bool) {
	cache, age, ok := loadMarketCache(path)
	if !ok || age > marketCacheTTL {
		return marketCache{}, false
	}
	return cache, true
}

func readMarketCacheStale(path string) (marketCache, bool) {
	cache, _, ok := loadMarketCache(path)
	return cache, ok
}

// toMarketResult 把磁盘索引转成 IPC 列表，并顺带补上已缓存的详情。
//
// skills.sh 的列表接口不返回简介与下载量，这些信息只能逐个详情页抓取。
// 详情一旦抓过就写入 marketAbout 缓存，列表返回时必须合并进来：
// 否则每次打开市场页，前端都要重新请求几百条详情，首屏会长时间停在「正在获取简介」。
func (s *Service) toMarketResult(cache marketCache, req ipc.MarketListRequest) ipc.MarketListResult {
	result := ipc.MarketListResult{
		Source:    cache.Source,
		FetchedAt: cache.FetchedAt,
		Items:     make([]ipc.MarketItemDTO, 0, len(cache.Items)),
	}
	about := s.marketAboutSnapshot()

	q := strings.ToLower(strings.TrimSpace(req.Query))
	limit := req.Limit
	if limit <= 0 {
		limit = len(cache.Items)
	}
	for _, item := range cache.Items {
		detail, hasDetail := about[item.Homepage]
		description := item.Description
		installs := item.Installs
		if hasDetail {
			if strings.TrimSpace(description) == "" && detail.Description != "" {
				description = detail.Description
			}
			if installs == 0 && detail.Installs > 0 {
				installs = detail.Installs
			}
		}
		if q != "" {
			haystack := strings.ToLower(item.Name + " " + item.Slug + " " + description + " " + strings.Join(item.Tags, " "))
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		result.Items = append(result.Items, ipc.MarketItemDTO{
			ID: item.ID, Slug: item.Slug, Name: item.Name, Description: description,
			Version: item.Version, Author: item.Author, Source: item.Source, Repo: item.Repo, Site: item.Site, Icon: item.Icon,
			DownloadURL: item.DownloadURL, Homepage: item.Homepage, Installs: installs,
			Stars: detail.Stars,
			Tags:  append([]string{}, item.Tags...),
		})
		if limit > 0 && len(result.Items) >= limit {
			break
		}
	}
	return result
}

// marketAboutSnapshot 读取详情缓存的副本，首次访问时从磁盘加载。
// 返回副本而非内部 map，避免调用方遍历时 getMarketDetails 并发写入导致崩溃。
func (s *Service) marketAboutSnapshot() map[string]marketAboutCacheEntry {
	s.marketMu.Lock()
	defer s.marketMu.Unlock()
	if s.marketAbout == nil {
		s.marketAbout = loadMarketAboutCache(s.paths.AppDir)
	}
	snapshot := make(map[string]marketAboutCacheEntry, len(s.marketAbout))
	for url, entry := range s.marketAbout {
		snapshot[url] = entry
	}
	return snapshot
}
