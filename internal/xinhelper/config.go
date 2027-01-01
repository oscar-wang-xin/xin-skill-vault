// Package xinhelper 承载「提示词浮窗」（xin-helper）的核心逻辑。
//
// xin-helper 是独立于主程序的可执行文件（cmd/xin-helper）。两边不通过 IPC：
// 提示词库（~/.xin/prompts 的 md 文件）是唯一数据源，浮窗配置放自己的 hud.json。
package xinhelper

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// Debugf 调试日志钩子（main 在设了 XINHELPER_LOG 时接上；平时是空函数）。
//
// 注意：低级鼠标钩子的回调里不许调它 —— 它会开文件、写盘、关文件，钩子回调里
// 做文件 IO 会撞 Windows 的 LowLevelHooksTimeout，钩子会被系统静默摘掉。
var Debugf = func(format string, args ...any) {}

// Config 对应 ~/.xin-skill-vault/hud.json（便携模式在 data/hud.json）。
//
// 两个进程都会写这个文件：主程序「设置 → 浮动栏」写上面的开关，浮窗自己写下面
// 这几个「浮窗自己的字段」（上次收集用的分类、浮标位置、面板尺寸）。所以浮窗保存时
// 一定要先把盘上的内容读回来、只改自己的字段再写（见 UpdateConfig）。
type Config struct {
	Enabled             bool    `json:"enabled"`
	Edge                string  `json:"edge"` // right | left | top | bottom
	Y                   float64 `json:"y"`    // 0..1：贴左右边时的纵向位置（0.5 = 垂直居中）
	DefaultExpanded     bool    `json:"defaultExpanded"`
	HoverExpand         bool    `json:"hoverExpand"`
	ToggleHotkey        string  `json:"toggleHotkey"`
	CollectHotkey       string  `json:"collectHotkey"`
	CollectCategoryMode string  `json:"collectCategoryMode"` // last | fixed
	FixedCategory       string  `json:"fixedCategory"`
	WordHandle          bool    `json:"wordHandle"`
	// Hidden 浮标被藏起来了（主程序托盘「提示词浮窗」切换的结果）。存盘 → 下次启动
	// 还按这个状态显示 / 隐藏，而不是回到默认的「显示」。
	Hidden bool `json:"hidden,omitempty"`
	// RestoreClipboard 为历史兼容保留：插入提示词已改为 Unicode 键盘输入，
	// 划词与收集只读选区或只读剪贴板文本，全程不修改系统剪贴板。
	RestoreClipboard    bool   `json:"restoreClipboard"`
	AutoStart           bool   `json:"autoStart"`
	LastCollectCategory string `json:"lastCollectCategory,omitempty"`

	// Theme 浮窗自己选的主题色 id（主程序 10 个主题之一）；空 = 跟随主程序的主题。
	Theme string `json:"theme,omitempty"`
	// CardView 提示词列表用卡片式展示（false = 列表）。
	CardView bool `json:"cardView,omitempty"`

	// 浮标位置（窗口左上角，DIP，含四周阴影边）与展开面板的尺寸（含阴影边）。
	// nil（JSON 里没有这两个键）表示还没记过：启动时回落到 placePoint（贴配置里的
	// 那条边）。不能用 0 当哨兵 —— (0,0) 是合法坐标（左上角那块屏的原点）。
	IconX *int `json:"iconX,omitempty"`
	IconY *int `json:"iconY,omitempty"`
	UserW int  `json:"userW,omitempty"` // >0 表示记住过（尺寸不会是 0，沿用 >0 判断）
	UserH int  `json:"userH,omitempty"`
}

// FileName 是浮窗配置文件的名（位于应用数据目录下）。
const FileName = "hud.json"

// ConfigPath 返回给定应用数据目录下的 hud.json 路径。
func ConfigPath(appDir string) string { return filepath.Join(appDir, FileName) }

// DefaultConfig 返回设计稿（2026-12-20）里定下的默认值。
//
// 默认：右边缘、收起成图标、悬停展开、Ctrl+Alt+P / Ctrl+Alt+S、
// 收集分类用「上次使用过的」、划词助手开。
func DefaultConfig() Config {
	return Config{
		Enabled:             false,
		Edge:                "right",
		Y:                   0.5,
		DefaultExpanded:     false,
		HoverExpand:         true,
		ToggleHotkey:        "Ctrl+Alt+P",
		CollectHotkey:       "Ctrl+Alt+S",
		CollectCategoryMode: "last",
		FixedCategory:       "未分类",
		WordHandle:          true,
		RestoreClipboard:    true,
		AutoStart:           false,
	}
}

// Normalize 把非法或空的值拉回默认值。读文件之后调用。
func (c *Config) Normalize() {
	def := DefaultConfig()
	switch c.Edge {
	case "right", "left", "top", "bottom":
	default:
		c.Edge = def.Edge
	}
	if c.Y < 0 || c.Y > 1 || c.Y != c.Y { // 含 NaN
		c.Y = def.Y
	}
	if strings.TrimSpace(c.ToggleHotkey) == "" {
		c.ToggleHotkey = def.ToggleHotkey
	}
	if strings.TrimSpace(c.CollectHotkey) == "" {
		c.CollectHotkey = def.CollectHotkey
	}
	if c.CollectCategoryMode != "last" && c.CollectCategoryMode != "fixed" {
		c.CollectCategoryMode = def.CollectCategoryMode
	}
	if strings.TrimSpace(c.FixedCategory) == "" {
		c.FixedCategory = def.FixedCategory
	}
}

// LoadConfig 读 hud.json。文件不存在时返回默认值（err 为 nil）。
func LoadConfig(path string) (Config, error) {
	def := DefaultConfig()
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return def, nil
	}
	if err != nil {
		return def, err
	}
	cfg := def
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return def, err
	}
	cfg.Normalize()
	return cfg, nil
}

// SaveConfig 原子写 hud.json（先写临时文件再改名）。
func SaveConfig(path string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data)
}

// writeFileAtomic 原子写一个小文件：写唯一临时文件 → Sync → 改名。
//
// 临时文件名带 pid + 纳秒：主程序和浮窗都会写 hud.json，共用固定的 .tmp 名时
// 一边正在写、另一边 os.Rename 会把它改名成正式文件 → 半截 JSON → 下次读盘报错、
// 配置整体回落默认值。
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := WriteTempName(path)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	// 先落盘再改名：断电时宁可看到旧文件，也不要一个空文件。
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// WriteTempName 返回某个文件「原子写」时用的临时文件名。
//
// pid + 纳秒 + 进程内自增序号：Windows 上 time.Now() 的分辨率可能只有几十毫秒，
// 光靠纳秒同一毫秒内两次保存就会撞名；跨进程则靠 pid 区分。
func WriteTempName(path string) string {
	return fmt.Sprintf("%s.tmp-%d-%d-%d", path, os.Getpid(), time.Now().UnixNano(), tempSeq.Add(1))
}

var tempSeq atomic.Uint64

// UpdateConfig 读盘上的 hud.json → 交给 mutate 改字段 → 原子写回，返回写回后的配置。
//
// 这是浮窗保存自己的字段（lastCollectCategory / iconX / iconY / userW / userH）的
// 统一入口：先从盘上读，就不会拿内存里的旧快照把主程序刚写的开关（比如 enabled=false）
// 覆盖回去。
//
// 两种失败要分清：
//   - 文件不存在（首次运行）：LoadConfig 返回默认值 + nil 错误，照常写；
//   - 读盘出别的错（句柄被占 / 坏 JSON / 磁盘瞬时错误）：**这次不写盘**，直接把错返回。
//     以前这里会拿默认值继续并整份写回 —— 一次瞬时 IO 错误就把用户的热键、开关、
//     收藏分类全部重置成默认值，而且写出来的还是合法 JSON，事后无从恢复。
//
// 读与写之间有一个很窄的窗口：主程序「设置 → 浮动栏」也在写这个文件（见
// dev/reviews/2026-12-21-full-review-2.md C#9）。写之前再比一次文件的指纹
// （存在 + 修改时间 + 大小），发现这中间被改过就重读重改一次。
func UpdateConfig(path string, mutate func(*Config)) (Config, error) {
	const maxAttempts = 5
	for attempt := 0; attempt < maxAttempts; attempt++ {
		before := fileStampOf(path)
		cfg, err := LoadConfig(path)
		if err != nil {
			Debugf("UpdateConfig: 读 %s 失败，这次不写盘: %v", path, err)
			return Config{}, err
		}
		mutate(&cfg)
		cfg.Normalize()
		if fileStampOf(path) != before {
			// 读的这段时间里被另一个进程改过：手上这份已经是旧的了，重读重改
			Debugf("UpdateConfig: %s 在读写之间被改过，重试（第 %d 次）", path, attempt+1)
			continue
		}
		if err := SaveConfig(path, cfg); err != nil {
			return Config{}, err
		}
		return cfg, nil
	}
	return Config{}, fmt.Errorf("xinhelper: %s 一直被别的进程改写，这次没有写回", path)
}

// fileStamp 一个文件的指纹：是否存在 + 修改时间 + 大小。
type fileStamp struct {
	exists bool
	mod    time.Time
	size   int64
}

func fileStampOf(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{exists: true, mod: fi.ModTime(), size: fi.Size()}
}

// ResolveCollectCategory 按配置决定收集时「分类」的默认值：
//   - collectCategoryMode == "fixed" → fixedCategory
//   - 否则 → 上次使用过的分类；没有就用「未分类」
func (c Config) ResolveCollectCategory() string {
	if c.CollectCategoryMode == "fixed" {
		if c.FixedCategory != "" {
			return c.FixedCategory
		}
		return "未分类"
	}
	if c.LastCollectCategory != "" {
		return c.LastCollectCategory
	}
	return "未分类"
}
