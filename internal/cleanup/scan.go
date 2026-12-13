package cleanup

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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
// one belongs to a rule and that the owning tool is not running.
func Delete(rules []Rule, paths []string) (trash.Result, error) {
	allowed := make([]string, 0, len(paths))
	for _, p := range paths {
		clean := filepath.Clean(p)
		if ruleFor(rules, clean) == nil {
			return trash.Result{}, fmt.Errorf("cleanup: %q is outside every cleanup rule", p)
		}
		allowed = append(allowed, clean)
	}
	// 同一规则只探一次进程：一批里可能选了同一工具的多个版本。
	checked := make(map[string]bool, len(rules))
	for _, p := range allowed {
		r := ruleFor(rules, p)
		if r == nil || checked[r.ID] || len(r.Processes) == 0 {
			continue
		}
		checked[r.ID] = true
		if name, running := processRunning(r.Processes); running {
			return trash.Result{}, fmt.Errorf("cleanup: %s 正在运行，先关闭再清理 %s", name, r.Label)
		}
	}
	return trash.Move(allowed)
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
