package vault

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/xinhelper"
)

// RuntimePlatform 当前运行平台（runtime.GOOS："windows" / "darwin" / "linux"）。
// 前端用它隐藏只在 Windows 可用的入口（xin-helper 浮动栏）—— 其它平台不显示「设置 → 浮动栏」。
func (s *Service) RuntimePlatform() string { return runtime.GOOS }

// 「设置 → 浮动栏」：读写 ~/.xin-skill-vault/hud.json，并在开关变化时拉起 / 退出 xin-helper.exe。

func (s *Service) helperConfigFile() string {
	return xinhelper.ConfigPath(s.paths.AppDir)
}

// helperStatusFile 是浮窗自己写的运行期状态（热键注册结果等），主程序只读。
func (s *Service) helperStatusFile() string {
	return filepath.Join(s.paths.AppDir, "hud-status.json")
}

// GetHelperStatus 读浮窗的运行期状态。
//
// hud-status.json 由 xin-helper 写、主程序只读；文件不存在或内容坏了都返回
// 零值——「读不到状态」不该让设置页报错，最多是不显示热键告警。
func (s *Service) GetHelperStatus() ipc.HelperStatusDTO {
	var out ipc.HelperStatusDTO
	raw, err := os.ReadFile(s.helperStatusFile())
	if err != nil {
		return out
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return ipc.HelperStatusDTO{}
	}
	return out
}

func helperConfigDTO(c xinhelper.Config) ipc.HelperConfigDTO {
	return ipc.HelperConfigDTO{
		Enabled:             c.Enabled,
		Edge:                c.Edge,
		Y:                   c.Y,
		DefaultExpanded:     c.DefaultExpanded,
		HoverExpand:         c.HoverExpand,
		ToggleHotkey:        c.ToggleHotkey,
		CollectHotkey:       c.CollectHotkey,
		CollectCategoryMode: c.CollectCategoryMode,
		FixedCategory:       c.FixedCategory,
		WordHandle:          c.WordHandle,
		RestoreClipboard:    c.RestoreClipboard,
		AutoStart:           c.AutoStart,
		LastCollectCategory: c.LastCollectCategory,
	}
}

func helperConfigFromDTO(d ipc.HelperConfigDTO) xinhelper.Config {
	return xinhelper.Config{
		Enabled:             d.Enabled,
		Edge:                d.Edge,
		Y:                   d.Y,
		DefaultExpanded:     d.DefaultExpanded,
		HoverExpand:         d.HoverExpand,
		ToggleHotkey:        d.ToggleHotkey,
		CollectHotkey:       d.CollectHotkey,
		CollectCategoryMode: d.CollectCategoryMode,
		FixedCategory:       d.FixedCategory,
		WordHandle:          d.WordHandle,
		RestoreClipboard:    d.RestoreClipboard,
		AutoStart:           d.AutoStart,
		LastCollectCategory: d.LastCollectCategory,
	}
}

// GetHelperConfig 读「设置 → 浮动栏」的配置（hud.json）。
func (s *Service) GetHelperConfig() ipc.HelperConfigDTO {
	cfg, err := xinhelper.LoadConfig(s.helperConfigFile())
	if err != nil {
		cfg = xinhelper.DefaultConfig()
	}
	return helperConfigDTO(cfg)
}

// SaveHelperConfig 保存浮窗配置：enabled 一开 → 拉起 xin-helper.exe；一关 → 让它退出。
//
// 先读磁盘上现有的 hud.json，再只覆盖 DTO 拥有的那些字段：浮窗自己也会往同一个
// 文件里写字段（浮标位置 iconX/iconY、面板尺寸 userW/userH 等），直接拿 DTO
// 拼一个 Config 覆盖会把它们抹掉，浮窗下次读回就丢了位置与尺寸。
// 写盘时还按原始 JSON 合并，连 Config 结构里没有的键也一并留着。
func (s *Service) SaveHelperConfig(req ipc.HelperConfigDTO) (ipc.HelperConfigDTO, error) {
	// 读盘的现有值做基底，DTO 里没有的扩展字段都保留。
	current, err := xinhelper.LoadConfig(s.helperConfigFile())
	if err != nil {
		current = xinhelper.DefaultConfig()
	}
	wasEnabled := current.Enabled
	cfg := helperConfigFromDTO(req)
	current = mergeHelperConfig(current, cfg)
	if current.Enabled && !wasEnabled {
		current.Hidden = false // 重新启用 = 要看到浮标，别沿用上次「隐藏」的状态
	}
	current.Normalize()
	if err := s.saveHelperConfig(current); err != nil {
		return ipc.HelperConfigDTO{}, ipc.Wrap(ipc.CodeIO, "保存浮动栏配置失败", err)
	}
	// 开机自启：写 / 删 HKCU\...\Run 里的 xin-helper 项（找不到 xin-helper.exe 时跳过）
	if p := helperExePath(); p != "" {
		_ = xinhelper.SetAutoStart(p, current.AutoStart)
	}
	if current.Enabled {
		if !xinhelper.HelperRunning() {
			s.startHelper()
		}
	} else {
		xinhelper.SignalQuit()
	}
	return helperConfigDTO(current), nil
}

// mergeHelperConfig 把 DTO 来的配置覆盖到磁盘上的现有配置之上。
//
// HelperConfigDTO 是「设置页能改的那几个字段」的完整集合，所以逐字段赋值即可；
// 不直接覆盖整个结构体，是为了让将来加进 Config 而 DTO 里没有的字段保持原值。
func mergeHelperConfig(current, next xinhelper.Config) xinhelper.Config {
	current.Enabled = next.Enabled
	current.Edge = next.Edge
	current.Y = next.Y
	current.DefaultExpanded = next.DefaultExpanded
	current.HoverExpand = next.HoverExpand
	current.ToggleHotkey = next.ToggleHotkey
	current.CollectHotkey = next.CollectHotkey
	current.CollectCategoryMode = next.CollectCategoryMode
	current.FixedCategory = next.FixedCategory
	current.WordHandle = next.WordHandle
	current.RestoreClipboard = next.RestoreClipboard
	current.AutoStart = next.AutoStart
	// LastCollectCategory 是浮窗的运行期状态（每次收集都会改 hud.json），不是设置项：
	// 设置页手里拿的是打开页面时的快照，跟着 DTO 覆盖会把浮窗刚记的分类写回旧值。
	return current
}

// saveHelperConfig 写回 hud.json，保留主程序不认识的扩展字段。
//
// xinhelper.SaveConfig 只序列化 Config 结构体，JSON 里多出来的键会被丢掉，
// 所以这里自己合并：原始 JSON 打底，DTO 拥有的键覆盖上去。
func (s *Service) saveHelperConfig(cfg xinhelper.Config) error {
	path := s.helperConfigFile()
	merged := map[string]json.RawMessage{}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &merged); err != nil {
			// 文件坏了：当成空对象重写一份，与 LoadConfig 的容错保持一致。
			merged = map[string]json.RawMessage{}
		}
	}
	owned, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(owned, &fields); err != nil {
		return err
	}
	for key, value := range fields {
		merged[key] = value
	}
	data, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	// 用带唯一临时名的原子写：浮窗也会写同一个文件，固定临时名会互相覆盖。
	return fsx.WriteFileAtomic(path, data, 0o600)
}

// StartHelperOnBoot 主程序启动时调用：hud.json 里 enabled=true 就拉起 xin-helper。
func (s *Service) StartHelperOnBoot() {
	if runtime.GOOS != "windows" {
		return // 浮窗只有 Windows 版：其它平台不碰 xin-helper 的启动
	}
	cfg, err := xinhelper.LoadConfig(s.helperConfigFile())
	if err == nil && cfg.Enabled && !xinhelper.HelperRunning() {
		s.startHelper()
	}
}

// HealHelperIfMissing enabled=true 但 xin-helper 不在跑（崩了 / 被任务管理器结束）时把它拉起来。
// 返回这次是否尝试了拉起；冷却（如 30 秒）由调用方控制。退出过程中不拉。
func (s *Service) HealHelperIfMissing() bool {
	if runtime.GOOS != "windows" || s.quitting.Load() {
		return false
	}
	cfg, err := xinhelper.LoadConfig(s.helperConfigFile())
	if err != nil || !cfg.Enabled {
		return false
	}
	if xinhelper.HelperRunning() {
		return false
	}
	s.startHelper()
	return true
}

// HelperEnabled 是否启用了提示词浮窗（hud.json 的 enabled）。
//
// 启用了的话：主程序点 × 只收进托盘（「关闭行为」设置不生效），托盘常驻。
func (s *Service) HelperEnabled() bool {
	if runtime.GOOS != "windows" {
		return false // 浮窗只有 Windows 版：其它平台恒为 false（关窗行为按「关闭行为」设置走）
	}
	cfg, err := xinhelper.LoadConfig(s.helperConfigFile())
	return err == nil && cfg.Enabled
}

// HelperShown 浮窗现在是否显示着（进程在跑、且没被藏起来）。
// 主程序托盘「提示词浮窗」的勾选用它：勾 = 显示中。
func (s *Service) HelperShown() bool {
	if runtime.GOOS != "windows" || !xinhelper.HelperRunning() {
		return false
	}
	return !xinhelper.LoadStatus(s.helperStatusFile()).Hidden
}

// ToggleHelperVisibility 主程序托盘「提示词浮窗」：切换浮动图标的显示 / 隐藏。
//
// 没启用就先启用并拉起 xin-helper；没在跑就拉起来。
func (s *Service) ToggleHelperVisibility() {
	cfg := s.GetHelperConfig()
	if !cfg.Enabled {
		_, _ = xinhelper.UpdateConfig(s.helperConfigFile(), func(c *xinhelper.Config) { c.Hidden = false })
		cfg.Enabled = true
		_, _ = s.SaveHelperConfig(cfg)
		return
	}
	if !xinhelper.HelperRunning() {
		// 从托盘把它拉起来 = 想「显示」：先清掉上次记下的 hidden，否则刚起来的浮窗还是藏着的
		_, _ = xinhelper.UpdateConfig(s.helperConfigFile(), func(c *xinhelper.Config) { c.Hidden = false })
		s.startHelper()
		return
	}
	go func() {
		for i := 0; i < 40; i++ {
			if xinhelper.SignalVisibilityToggle() {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
}

// ToggleWordHandle 主程序托盘「划词助手」：切换划词助手开关，返回切换后的状态。
func (s *Service) ToggleWordHandle() bool {
	cfg := s.GetHelperConfig()
	on := !cfg.WordHandle
	cfg.WordHandle = on
	_, _ = s.SaveHelperConfig(cfg)
	return on
}

// StopHelper 让 xin-helper 退出（主程序退出时调用）。
func (s *Service) StopHelper() {
	xinhelper.SignalQuit()
}

// helperExePath 找主程序同级目录下的 xin-helper.exe（没有就返回 ""）。
func helperExePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	p := filepath.Join(filepath.Dir(exe), "xin-helper.exe")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

func (s *Service) startHelper() {
	if p := helperExePath(); p != "" {
		_ = exec.Command(p).Start()
	}
}
