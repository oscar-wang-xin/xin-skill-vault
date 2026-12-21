package vault

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

const skillFileName = "SKILL.md"

// CheckSkillsHealth 做一次只读体检：只汇总现状，不改任何文件或数据库记录。
//
// 检查范围：技能库里每个目录的 SKILL.md 是否可读可解析、description 是否缺失、
// frontmatter name 与目录名是否一致、声明的依赖是否在库、已分发的目标是否还在。
func (s *Service) CheckSkillsHealth() (ipc.HealthReport, error) {
	started := time.Now()
	s.beginOp()
	defer s.endOp()

	root := s.paths.Skills
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return ipc.HealthReport{}, ipc.Wrap(ipc.CodeIO, "读取技能库目录失败", err)
	}

	report := ipc.HealthReport{Issues: make([]ipc.HealthIssue, 0, 16)}
	inVault := make(map[string]bool, len(entries))
	type pendingDep struct {
		slug string
		name string
		dep  string
	}
	deps := make([]pendingDep, 0, 8)

	collect := func(slug, dir string, disabled bool) {
		report.Checked++
		raw, err := os.ReadFile(filepath.Join(dir, skillFileName))
		if err != nil {
			message := "目录里没有可读的 SKILL.md"
			if !errors.Is(err, fs.ErrNotExist) {
				message = "SKILL.md 无法读取：" + err.Error()
			}
			report.Issues = append(report.Issues, ipc.HealthIssue{
				Kind: "missing-skill-md", Severity: "error", Slug: slug,
				Detail: message, Target: dir, Disabled: disabled,
			})
			return
		}
		meta, err := fsx.ParseFrontmatter(raw)
		if err != nil {
			report.Issues = append(report.Issues, ipc.HealthIssue{
				Kind: "frontmatter", Severity: "error", Slug: slug,
				Detail: "frontmatter 解析失败：" + err.Error(),
				Target: filepath.Join(dir, skillFileName), Disabled: disabled,
			})
			return
		}
		if strings.TrimSpace(meta.Description) == "" {
			report.Issues = append(report.Issues, ipc.HealthIssue{
				Kind: "missing-description", Severity: "warn", Slug: slug,
				Name:   meta.Name,
				Detail: "frontmatter 没有 description，列表与市场里会没有简介",
				Target: filepath.Join(dir, skillFileName), Disabled: disabled,
			})
		}
		// frontmatter 的 name 与目录名不一致会让安装器落错目录（中文名被截断那类问题）。
		// 但有两种情况是刻意的，不能算问题，见 dirMatchesName。
		if name := strings.TrimSpace(meta.Name); name != "" && !dirMatchesName(slug, name) {
			report.Issues = append(report.Issues, ipc.HealthIssue{
				Kind: "name-mismatch", Severity: "warn", Slug: slug, Name: name,
				Detail: "frontmatter name 与目录名不一致，安装器会按 name 落目录",
				Target: name, Disabled: disabled,
			})
		}
		for _, dep := range meta.Requires {
			deps = append(deps, pendingDep{slug: slug, name: meta.Name, dep: dep})
		}
	}

	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() {
			continue
		}
		if name == agentDisabledDir {
			// 停用的技能放在 .disabled 下，同样要体检，只是标记出来。
			disabledEntries, derr := os.ReadDir(filepath.Join(root, name))
			if derr != nil {
				continue
			}
			for _, sub := range disabledEntries {
				if sub.IsDir() {
					inVault[sub.Name()] = true
					collect(sub.Name(), filepath.Join(root, name, sub.Name()), true)
				}
			}
			continue
		}
		if strings.HasPrefix(name, ".") {
			continue
		}
		inVault[name] = true
		collect(name, filepath.Join(root, name), false)
	}

	// 依赖：库里有就算满足，停用的也算（安装位置在库里）。
	for _, item := range deps {
		if inVault[item.dep] {
			continue
		}
		report.Issues = append(report.Issues, ipc.HealthIssue{
			Kind: "missing-dependency", Severity: "warn", Slug: item.slug, Name: item.name,
			Detail: "声明的依赖不在技能库", Target: item.dep,
		})
	}

	// 已分发的目标：数据库说分发过，但磁盘上没有对应条目。
	s.collectBrokenLinks(&report)

	sort.SliceStable(report.Issues, func(i, j int) bool {
		a, b := report.Issues[i], report.Issues[j]
		if a.Severity != b.Severity {
			return severityRank(a.Severity) < severityRank(b.Severity)
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Slug < b.Slug
	})
	for _, issue := range report.Issues {
		switch issue.Severity {
		case "error":
			report.Counts.Error++
		case "warn":
			report.Counts.Warn++
		default:
			report.Counts.Info++
		}
	}
	report.Healthy = report.Counts.Error == 0 && report.Counts.Warn == 0
	report.TookMs = time.Since(started).Milliseconds()
	return report, nil
}

func severityRank(severity string) int {
	switch severity {
	case "error":
		return 0
	case "warn":
		return 1
	default:
		return 2
	}
}

// dirMatchesName 判断目录名与 frontmatter name 是否「对得上」。
//
// 两种刻意的不一致不算问题：
//   - 中文目录 + ASCII name：双轨命名，安装器用 name，仓库树里用中文；
//   - 撞名安装加的来源后缀：<name>_<source> 或 <name>__<source>，市场装两个同名技能时才出现。
func dirMatchesName(dir, name string) bool {
	if strings.EqualFold(dir, name) {
		return true
	}
	if !isASCII(dir) {
		return true
	}
	lowerDir := strings.ToLower(dir)
	return strings.HasPrefix(lowerDir, strings.ToLower(name)+"_")
}

func isASCII(value string) bool {
	for _, r := range value {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

// collectBrokenLinks 查出「记录为已分发、目标却不存在」的关系。
//
// 只报告不修复：修复要动 Agent 目录，属于另一个动作。
func (s *Service) collectBrokenLinks(report *ipc.HealthReport) {
	if s.conn == nil {
		return
	}
	rows, err := s.conn.Query(`
SELECT s.slug, s.name, sa.agent_id, sa.target_path
FROM skill_agents sa JOIN skills s ON s.id = sa.skill_id
ORDER BY s.slug`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var slug, name, agentID, target string
		if err := rows.Scan(&slug, &name, &agentID, &target); err != nil {
			return
		}
		if _, statErr := os.Lstat(target); statErr == nil {
			continue
		}
		report.Issues = append(report.Issues, ipc.HealthIssue{
			Kind: "broken-link", Severity: "error", Slug: slug, Name: name,
			Detail: "记录为已分发，但目标不存在",
			Target: target,
		})
	}
	if err := rows.Err(); err != nil {
		// 读一半就停时不能假装「已经没有别的失效链接了」，但这条函数只出报告
		// 不改数据，所以留下日志而不把整次体检打断。
		slog.Warn("health broken-link scan incomplete", "error", err)
	}
}
