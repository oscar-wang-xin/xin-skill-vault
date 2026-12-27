package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// 探测原则：判断 Agent 本体是否装在本机，不以技能目录是否存在为依据。
//
// 技能目录可能被技能安装器顺手建出空壳（<dir>/skills），卸载后也可能连同
// logs/debug/cache 等运行目录一起残留；反过来，刚装好的 Agent 可能还没有
// 分发过任何技能，技能目录是空的或尚未建立。
//
// 因此判定顺序为：可执行文件（最强）→ Agent 配置根是否有本体内容。
// 配置根为空目录时视为存在（覆盖刚装好还没运行的情况）；只含技能目录、
// .DS_Store 或运行残留目录时不算本体存在，仅记为疑似残留（见 Residual）。

// skillsDirNames 是各 Agent 存放技能的末级目录名。
var skillsDirNames = map[string]bool{"skills": true, "library": true}

// leftoverDirNames 是 Agent 运行时生成、卸载后容易残留的目录名。
// 配置根里只剩这些目录与 skills 时，不能认为工具还装着。
var leftoverDirNames = map[string]bool{
	"logs": true, "log": true, "debug": true, "diagnostics": true, "cache": true,
}

// Root 返回技能目录对应的 Agent 配置根。
//
//   - ~/.claude/skills          → ~/.claude
//   - ~/.config/opencode/skills → ~/.config/opencode
//   - ~/.config/magpie/library  → ~/.config/magpie
//
// 末级不是 skills / library 时返回空串，调用方据此跳过根目录信号。
func Root(skillsPath string) string {
	clean := filepath.Clean(strings.TrimSpace(skillsPath))
	if clean == "" {
		return ""
	}
	if !skillsDirNames[strings.ToLower(filepath.Base(clean))] {
		return ""
	}
	root := filepath.Dir(clean)
	if root == clean {
		return ""
	}
	return root
}

// HasSubstance 报告配置根是否可视为 Agent 本体存在。
//
// 空目录视为存在；只含 skills / library、.DS_Store 或运行残留目录的视为空壳。
// 目录无法读取时按无内容处理。
func HasSubstance(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	if len(entries) == 0 {
		return true
	}
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if name == ".ds_store" {
			continue
		}
		if entry.IsDir() && (skillsDirNames[name] || leftoverDirNames[name]) {
			continue
		}
		return true
	}
	return false
}

// binFinder 缓存一次探测要查的额外命令目录，避免每条 Agent 重复读注册表与拼路径。
type BinFinder struct {
	dirs []string
}

func NewBinFinder(home string) *BinFinder {
	var dirs []string
	if home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, "bin"),
			filepath.Join(home, "go", "bin"),
			filepath.Join(home, ".cargo", "bin"),
			filepath.Join(home, ".bun", "bin"),
		)
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		dirs = append(dirs, filepath.Join(appData, "npm"))
	}
	dirs = append(dirs, registryPATH()...)
	return &BinFinder{dirs: dirs}
}

// find 按优先级查找命令：进程 PATH → 用户工具目录 → 注册表 PATH（Windows）。
func (f *BinFinder) find(name string) string {
	if name == "" {
		return ""
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, dir := range f.dirs {
		if dir == "" {
			continue
		}
		if p, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return p
		}
	}
	return ""
}

// own 返回命令实际路径；BinNot 判定为其他程序的命令不算命中。
func (f *BinFinder) own(entry CatalogEntry) string {
	for _, name := range entry.Bins {
		p := f.find(name)
		if p == "" {
			continue
		}
		if entry.BinNot != nil && entry.BinNot(p) {
			continue
		}
		return p
	}
	return ""
}

func binAt(name, home string) string {
	return NewBinFinder(home).find(name)
}

func ownBin(entry CatalogEntry, home string) string {
	return NewBinFinder(home).own(entry)
}

// Installed 判定 Agent 是否装在本机。
//
// expand 负责把 ~ 与环境变量展开成绝对路径；传 nil 时按原样使用。
func Installed(entry CatalogEntry, expand func(string) string) bool {
	home, _ := os.UserHomeDir()
	return InstalledWithHome(entry, expand, home, nil)
}

// InstalledWithHome 允许调用方复用 home 与 binFinder，供整份清单一次探测。
func InstalledWithHome(entry CatalogEntry, expand func(string) string, home string, finder *BinFinder) bool {
	if expand == nil {
		expand = func(value string) string { return value }
	}
	if finder == nil {
		finder = NewBinFinder(home)
	}
	// 信号一：命令行工具在 PATH / 用户工具目录 / 注册表 PATH 上，工具本体确实可用。
	if finder.own(entry) != "" {
		return true
	}
	// 信号二：配置根存在，且不是安装器预建或卸载后留下的空壳。
	// 技能目录本身不参与「是否装了工具」的判断。
	if root := Root(expand(entry.Path)); root != "" && HasSubstance(root) {
		return true
	}
	return false
}

// Installed 复用本查找器判定单个 Agent，供整份清单共用一次 PATH/注册表缓存。
func (f *BinFinder) Installed(entry CatalogEntry, expand func(string) string) bool {
	return InstalledWithHome(entry, expand, "", f)
}

// Residual 在已算出 installed 时复用结果，避免重复扫描。
func (f *BinFinder) Residual(entry CatalogEntry, expand func(string) string, installed bool) bool {
	return ResidualFrom(entry, expand, installed)
}

// Residual 报告「有目录痕迹，但既没有可执行文件，也没有配置根本体内容」。
func Residual(entry CatalogEntry, expand func(string) string) bool {
	return ResidualFrom(entry, expand, Installed(entry, expand))
}

// ResidualFrom 在已算出 Installed 时复用结果，避免二次扫描。
func ResidualFrom(entry CatalogEntry, expand func(string) string, installed bool) bool {
	if installed {
		return false
	}
	if expand == nil {
		expand = func(value string) string { return value }
	}
	skillsPath := expand(entry.Path)
	if info, err := os.Stat(skillsPath); err == nil && info.IsDir() {
		return true
	}
	if root := Root(skillsPath); root != "" {
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}
