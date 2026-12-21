package cleanup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/trash"
)

// Item is one cleanable entry.
type Item struct {
	RuleID   string   `json:"ruleId"`
	Label    string   `json:"label"`
	Category Category `json:"category"`
	Path     string   `json:"path"`
	// Version is set for versioned directories (the part before the first
	// dash), so the UI can group the old releases of one tool.
	Version  string    `json:"version,omitempty"`
	Size     int64     `json:"size"`
	Files    int       `json:"files"`
	Modified time.Time `json:"modified"`
	// Keep marks the entry the policy preserves. The UI shows it greyed out
	// and the delete endpoint refuses it.
	Keep     bool   `json:"keep"`
	Risk     Risk   `json:"risk"`
	Evidence string `json:"evidence"`
	// Blocked names a running process that owns the item. The UI disables
	// the checkbox and Delete refuses, because moving files out from under
	// a live installer can leave the tool half-broken.
	Blocked string `json:"blocked,omitempty"`
}

// Report is the result of one scan.
type Report struct {
	Items []Item `json:"items"`
	// Reclaim is the size of every item that is not kept.
	Reclaim int64 `json:"reclaim"`
	Total   int64 `json:"total"`
	// Missing lists rules whose root does not exist on this machine.
	Missing []string `json:"missing"`
}

// Scan walks every rule. A missing root is not an error: the tool simply is
// not installed here.
func Scan(rules []Rule) (Report, error) {
	rep := Report{Items: []Item{}, Missing: []string{}}
	for _, r := range rules {
		root, err := fsx.ExpandHome(r.Root)
		if err != nil {
			return rep, fmt.Errorf("cleanup: rule %s: %w", r.ID, err)
		}
		if _, err := os.Stat(root); err != nil {
			rep.Missing = append(rep.Missing, r.ID)
			continue
		}

		// One process probe per rule: the answer cannot change between the
		// versions of one tool.
		blocked := ""
		if name, running := processRunning(r.Processes); running {
			blocked = name
		}

		if r.DirPattern == "" {
			item := describe(r, root, "")
			item.Blocked = blocked
			rep.Items = append(rep.Items, item)
			continue
		}

		items, err := scanVersioned(r, root)
		if err != nil {
			return rep, fmt.Errorf("cleanup: rule %s: %w", r.ID, err)
		}
		for i := range items {
			items[i].Blocked = blocked
		}
		rep.Items = append(rep.Items, items...)
	}
	for _, it := range rep.Items {
		rep.Total += it.Size
		if !it.Keep {
			rep.Reclaim += it.Size
		}
	}
	return rep, nil
}

// scanVersioned lists version-shaped directories and keeps the newest ones
// according to the rule's policy.
func scanVersioned(r Rule, root string) ([]Item, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		name string
		dir  string
		ver  [3]int
	}
	var found []candidate
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		ver, ok := versionOf(name)
		if !ok {
			continue
		}
		found = append(found, candidate{name: name, dir: filepath.Join(root, name), ver: ver})
	}
	// Newest first: the keep policy counts from the top.
	sort.Slice(found, func(i, j int) bool {
		a, b := found[i].ver, found[j].ver
		for k := 0; k < 3; k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return found[i].name > found[j].name
	})

	items := make([]Item, 0, len(found))
	for i, c := range found {
		it := describe(r, c.dir, c.name)
		it.Keep = keepByPolicy(r.Keep, i, it.Modified)
		items = append(items, it)
	}
	return items, nil
}

// keepByPolicy decides whether the entry at rank i stays.
func keepByPolicy(p KeepPolicy, rank int, modified time.Time) bool {
	switch p.Kind {
	case "newest":
		return rank < p.Count
	case "age":
		return time.Since(modified) < time.Duration(p.Days)*24*time.Hour
	default:
		return false
	}
}

// describe collects size, file count and the latest modification time.
func describe(r Rule, path, versionName string) Item {
	size, files, mod := pathStats(path)
	return Item{
		RuleID:   r.ID,
		Label:    r.Label,
		Category: r.Category,
		Path:     path,
		Version:  versionOf2(versionName),
		Size:     size,
		Files:    files,
		Modified: mod,
		Risk:     r.Risk,
		Evidence: r.Evidence,
	}
}

// pathStats sums file sizes and reports the newest modification time.
func pathStats(p string) (size int64, files int, mod time.Time) {
	info, err := os.Stat(p)
	if err != nil {
		return 0, 0, time.Time{}
	}
	mod = info.ModTime()
	if !info.IsDir() {
		return info.Size(), 1, mod
	}
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		size += fi.Size()
		files++
		if fi.ModTime().After(mod) {
			mod = fi.ModTime()
		}
		return nil
	})
	return size, files, mod
}

var versionShape = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)`)

// versionOf parses "0.177.3-x86_64-pc-windows-msvc".
func versionOf(name string) ([3]int, bool) {
	m := versionShape.FindStringSubmatch(name)
	if m == nil {
		return [3]int{}, false
	}
	var v [3]int
	for i := 0; i < 3; i++ {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// versionOf2 returns the display label for a version directory.
func versionOf2(name string) string {
	if name == "" {
		return ""
	}
	if idx := strings.Index(name, "-"); idx > 0 {
		return name[:idx]
	}
	return name
}

// Delete sends the given paths to the system trash after checking that each
// one belongs to a rule, is not protected by the keep policy, and that the
// owning tool is not running.
//
// 保留策略必须在这里重算：Item.Keep 只让界面把它置灰，前端提交上来的
// 路径完全可能是「最新版本」那一条，后端不能把唯一约束交给前端。
// ErrInvalid 表示请求本身不合法（路径不在任何清理规则里 / 受保留策略保护 / 正在运行），
// 与扫描时的 I/O 错误区分：前者是参数问题（InvalidArg），后者是环境问题（IO）。
var ErrInvalid = errors.New("cleanup: invalid request")

func Delete(rules []Rule, paths []string) (trash.Result, error) {
	allowed := make([]string, 0, len(paths))
	var skipped []string
	// 每条规则只扫一次：inspectTarget 的版本型分支要重跑整条规则才能算出
	// Keep，勾了 N 个版本就变成 N 次整棵目录树的 WalkDir。缓存按规则 ID
	// 复用，扫描结果在一批请求里是同一个快照。
	scans := make(map[string][]Item, len(rules))
	for _, p := range paths {
		clean := filepath.Clean(p)
		r := ruleFor(rules, clean)
		if r == nil {
			return trash.Result{}, fmt.Errorf("cleanup: %q is outside every cleanup rule: %w", p, ErrInvalid)
		}
		item, err := inspectTarget(*r, clean, scans)
		if errors.Is(err, errTargetGone) {
			// 目标在扫描之后被手动删掉/改名了：用户要的就是「它没了」，
			// 跳过这一条，别让一条过期路径把整批都拒了；但要记下来如实回报。
			skipped = append(skipped, p)
			continue
		}
		if err != nil {
			return trash.Result{}, err
		}
		if item.Keep {
			return trash.Result{}, fmt.Errorf("cleanup: %s 受保留策略保护，不能删除 %s: %w",
				r.Label, filepath.Base(clean), ErrInvalid)
		}
		if item.Blocked != "" {
			return trash.Result{}, fmt.Errorf("cleanup: %s 正在运行，先关闭再清理 %s: %w", item.Blocked, r.Label, ErrInvalid)
		}
		allowed = append(allowed, clean)
	}
	res, moveErr := trash.Move(allowed)
	res.Skipped = skipped
	return res, moveErr
}

// errTargetGone 表示目标路径在扫描之后已经不存在了。
var errTargetGone = errors.New("cleanup: target no longer exists")

// inspectTarget 重新算一遍某个具体路径的 Keep / Blocked。
//
// 版本型规则要在同类目录里按版本号排序才知道谁被保留，所以这里重跑一遍
// 该规则的扫描再取目标那一条；普通规则只需要现算一次描述。scans 按规则 ID
// 缓存扫描结果，nil 表示不缓存（自用一次性调用）。
func inspectTarget(r Rule, clean string, scans map[string][]Item) (Item, error) {
	root, err := fsx.ExpandHome(r.Root)
	if err != nil {
		return Item{}, fmt.Errorf("cleanup: rule %s: %w", r.ID, err)
	}
	if r.DirPattern == "" {
		if _, err := os.Lstat(clean); err != nil {
			if os.IsNotExist(err) {
				return Item{}, errTargetGone
			}
			return Item{}, fmt.Errorf("cleanup: %s: %w", clean, err)
		}
		item := describe(r, clean, "")
		if name, running := processRunning(r.Processes); running {
			item.Blocked = name
		}
		return item, nil
	}
	items, err := ruleScan(r, root, scans)
	if err != nil {
		return Item{}, err
	}
	for _, item := range items {
		if samePath(item.Path, clean) {
			if name, running := processRunning(r.Processes); running {
				item.Blocked = name
			}
			return item, nil
		}
	}
	// 扫不到这一条：先看它是不是已经不在磁盘上了（跳过），否则才是
	// 真正「不属于这条规则」的路径（拒绝）。
	if _, err := os.Lstat(clean); err != nil {
		if os.IsNotExist(err) {
			return Item{}, errTargetGone
		}
		return Item{}, fmt.Errorf("cleanup: %s: %w", clean, err)
	}
	return Item{}, fmt.Errorf("cleanup: %q is not a version directory of rule %s", clean, r.ID)
}

// ruleScan 返回一条版本型规则的扫描结果，优先走 scans 缓存。
func ruleScan(r Rule, root string, scans map[string][]Item) ([]Item, error) {
	if items, ok := scans[r.ID]; ok {
		return items, nil
	}
	items, err := scanVersioned(r, root)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("cleanup: rule %s: %w", r.ID, err)
		}
		// 规则根目录都没了：底下的目标都算「已不存在」。
		items = nil
	}
	if scans != nil {
		scans[r.ID] = items
	}
	return items, nil
}

// samePath 比较两个路径是否指向同一个位置；Windows 上大小写不敏感。
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if a == b {
		return true
	}
	return runtime.GOOS == "windows" && strings.EqualFold(a, b)
}

// ruleFor returns the rule that owns path, or nil.
func ruleFor(rules []Rule, path string) *Rule {
	for i := range rules {
		if belongsTo(rules[i], path) {
			return &rules[i]
		}
	}
	return nil
}

// belongsTo reports whether path sits under one rule's root and, for
// versioned rules, is a version directory itself rather than a file inside.
func belongsTo(r Rule, path string) bool {
	root, err := fsx.ExpandHome(r.Root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	if r.DirPattern == "" {
		return true
	}
	if strings.ContainsRune(rel, filepath.Separator) {
		return false
	}
	ok, _ := regexp.MatchString(r.DirPattern, rel)
	return ok
}

// belongsToAny reports whether any rule owns path.
func belongsToAny(rules []Rule, path string) bool { return ruleFor(rules, path) != nil }
