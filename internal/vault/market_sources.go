package vault

import (
	"net/url"
	"sort"
	"strings"
	"time"

	"xinskillvault/internal/config"
	"xinskillvault/internal/ipc"
)

// GetMarketSources 返回配置里的市场源副本。
func (s *Service) GetMarketSources() []ipc.MarketSourceDTO {
	cfg := s.configSnapshot()
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	return marketSourcesDTO(cfg.MarketSources)
}

func marketSourcesDTO(sources []config.MarketSource) []ipc.MarketSourceDTO {
	out := make([]ipc.MarketSourceDTO, 0, len(sources))
	for _, src := range sources {
		out = append(out, ipc.MarketSourceDTO{
			ID: src.ID, Name: src.Name, URL: src.URL, Kind: src.Kind,
			Enabled: src.Enabled, Priority: src.Priority, LastSync: src.LastSync,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Priority < out[j].Priority })
	return out
}

// SetMarketSources 校验并保存市场源；返回规范化后的列表。
func (s *Service) SetMarketSources(sources []ipc.MarketSourceDTO) ([]ipc.MarketSourceDTO, error) {
	s.beginOp()
	s.cfgMu.Lock()
	locked := true
	defer func() {
		if locked {
			s.cfgMu.Unlock()
		}
	}()
	defer s.endOp()
	// 写入前在锁内取当前配置，避免读到别人的半成品。
	cfg := s.cfg
	if len(sources) > 20 {
		return nil, ipc.NewError(ipc.CodeInvalidArg, "市场源最多 20 个")
	}
	seen := make(map[string]bool, len(sources))
	previousByID := make(map[string]config.MarketSource, len(cfg.MarketSources))
	previousByURL := make(map[string]config.MarketSource, len(cfg.MarketSources))
	for _, src := range cfg.MarketSources {
		previousByID[src.ID] = src
		previousByURL[src.URL] = src
	}
	next := make([]config.MarketSource, 0, len(sources))
	for i, src := range sources {
		id := strings.TrimSpace(src.ID)
		name := strings.TrimSpace(src.Name)
		rawURL := strings.TrimSpace(src.URL)
		kind := src.Kind
		if kind != "skills.sh" {
			kind = "json"
		}
		if id == "" || name == "" || rawURL == "" {
			return nil, ipc.NewError(ipc.CodeInvalidArg, "市场源的 id、名称和地址都不能为空")
		}
		if seen[id] {
			return nil, ipc.NewError(ipc.CodeInvalidArg, "市场源 id 重复："+id)
		}
		parsed, err := url.Parse(rawURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, ipc.NewError(ipc.CodeInvalidArg, "市场源地址必须以 http(s):// 开头")
		}
		seen[id] = true
		lastSync := strings.TrimSpace(src.LastSync)
		if previous, ok := previousByID[id]; ok {
			lastSync = mergeLastSync(lastSync, previous.LastSync)
		}
		if previous, ok := previousByURL[rawURL]; ok {
			lastSync = mergeLastSync(lastSync, previous.LastSync)
		}
		next = append(next, config.MarketSource{
			ID: id, Name: name, URL: rawURL, Kind: kind,
			Enabled: src.Enabled, Priority: i + 1, LastSync: lastSync,
		})
	}
	cfg.MarketSources = next
	if err := config.Save(s.paths.ConfigFile, cfg); err != nil {
		return nil, ipc.Wrap(ipc.CodeIO, "保存市场源失败", err)
	}
	s.cfg = cfg
	s.cfgMu.Unlock()
	locked = false
	s.restartMarketBackground(true)
	return marketSourcesDTO(next), nil
}

// mergeLastSync 保留后端已有的较新同步时间，避免前端旧状态把它覆盖。
func mergeLastSync(current, previous string) string {
	if previous == "" {
		return current
	}
	if current == "" {
		return previous
	}
	cur, curErr := time.Parse(time.RFC3339, current)
	prev, prevErr := time.Parse(time.RFC3339, previous)
	if curErr != nil {
		return previous
	}
	if prevErr != nil {
		return current
	}
	if prev.After(cur) {
		return previous
	}
	return current
}
