package vault

import (
	"context"
	"log/slog"
	"time"

	"xinskillvault/internal/config"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/market"
)

const (
	marketBackgroundDetailAge   = 6 * time.Hour
	marketBackgroundDetailLimit = 120
)

// 测试可缩短首次等待时间。
var marketBackgroundInitialWait = 2 * time.Second

// startMarketBackground 启动后台市场刷新；runNow 为 true 时先立即刷新一次。
func (s *Service) startMarketBackground(runNow bool) {
	if !s.marketBgAllowed {
		return
	}
	cfg := s.configSnapshot()
	interval := normalizeMarketRefreshMinutes(cfg.MarketRefreshMinutes)
	enabled := cfg.MarketAutoRefresh
	sources := cfg.MarketSources

	s.marketBgMu.Lock()
	defer s.marketBgMu.Unlock()
	if s.marketBgCancel != nil {
		s.marketBgCancel()
		s.marketBgCancel = nil
		s.marketBgWG.Wait()
	}
	if !enabled {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.marketBgCancel = cancel
	s.marketBgWG.Add(1)
	go func() {
		defer s.marketBgWG.Done()
		s.marketRefreshLoop(ctx, time.Duration(interval)*time.Minute, sources, runNow)
	}()
}

// restartMarketBackground 在设置变化后按新间隔重建任务；测试未启动服务时不会触发。
func (s *Service) restartMarketBackground(runNow bool) {
	if !s.marketBgAllowed {
		return
	}
	s.startMarketBackground(runNow)
}

// stopMarketBackground 取消并等待后台任务退出。
func (s *Service) stopMarketBackground() {
	s.marketBgMu.Lock()
	defer s.marketBgMu.Unlock()
	if s.marketBgCancel == nil {
		return
	}
	s.marketBgCancel()
	s.marketBgCancel = nil
	s.marketBgWG.Wait()
}

func (s *Service) marketRefreshLoop(ctx context.Context, interval time.Duration, sources []config.MarketSource, runNow bool) {
	initial := interval
	if runNow {
		initial = marketBackgroundInitialWait
	}
	timer := time.NewTimer(initial)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.refreshMarketCaches(ctx, sources)
			timer.Reset(interval)
		}
	}
}

// refreshMarketCaches 刷新所有已启用市场的列表，并分批补齐/更新详情缓存。
func (s *Service) refreshMarketCaches(ctx context.Context, sources []config.MarketSource) {
	done := trackOp("market refresh")
	details := 0
	defer func() { done("sources", len(sources), "details", details) }()
	for _, source := range sources {
		if !source.Enabled {
			continue
		}
		result, err := s.listMarket(ctx, ipc.MarketListRequest{
			SourceURL: source.URL,
			Refresh:   true,
		}, false)
		if err != nil {
			slog.Warn("background market list refresh failed", "source", source.URL, "error", err)
			continue
		}

		urls := make([]string, 0, len(result.Items))
		for _, item := range result.Items {
			if market.IsSkillsShDetailURL(item.Homepage) {
				urls = append(urls, item.Homepage)
			}
		}
		if len(urls) == 0 {
			continue
		}
		detail, err := s.getMarketDetails(ctx, urls, marketBackgroundDetailAge, marketBackgroundDetailLimit)
		if err != nil {
			slog.Warn("background market detail refresh failed", "source", source.URL, "error", err)
			continue
		}
		details += len(detail.Items)
	}
}
