package vault

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// ScanAgentDirs 对比 Agent 技能目录与技能库，返回 changed / missing / unmanaged。
// 只扫描每个目标目录的一级子目录；内容哈希与仓库副本一致时只计数，不返回明细。
func (s *Service) ScanAgentDirs(req ipc.ScanAgentDirsRequest) (ipc.ScanAgentDirsResult, error) {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.ScanAgentDirsResult{}, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	list, err := s.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil {
		return ipc.ScanAgentDirsResult{}, err
	}
	bySlug := make(map[string]ipc.SkillDTO, len(list))
	for _, skill := range list {
		bySlug[skill.Slug] = skill
	}

	result := ipc.ScanAgentDirsResult{Findings: []ipc.AgentFinding{}, Entries: []ipc.AgentDirEntry{}, Errors: []ipc.ScanError{}}
	done := trackOp("agent scan")
	defer func() {
		done("agents", len(req.Targets), "scanned", result.Scanned, "errors", len(result.Errors))
		// 只报数量时无法定位是哪个目录出错，逐条记下路径（最多 10 条）。
		for i, item := range result.Errors {
			if i >= 10 {
				slog.Warn("agent scan error", "more", len(result.Errors)-10)
				break
			}
			slog.Warn("agent scan error", "path", item.Path, "error", item.Message)
		}
	}()
	scannedTargets := make(map[string]bool)
	scanPaths := make([]string, 0, len(req.Targets))
	for _, target := range req.Targets {
		if path := s.paths.ExpandPath(strings.TrimSpace(target.Path)); path != "" {
			scanPaths = append(scanPaths, path)
		}
	}
	prefetchDone := trackOp("agent scan/read")
	cache := s.newSkillReadCache(skillDirsToScan(scanPaths))
	prefetchDone("dirs", len(cache))

	for _, target := range req.Targets {
		path := s.paths.ExpandPath(strings.TrimSpace(target.Path))
		if path == "" {
			continue
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			// 目录还不存在是正常状态：Agent 装了、但用户还没往里分过技能。
			// 也不排除外接盘没挂载 —— 两种情况都不参与对账，
			// 已分发关系原样保留，目录重新出现后自动恢复。
			if os.IsNotExist(err) {
				continue
			}
			result.Errors = append(result.Errors, ipc.ScanError{Path: path, Message: "无法读取目录"})
			continue
		}
		scannedTargets[target.ID] = true
		found := make(map[string]bool, len(entries))
		for _, entry := range entries {
			dir := filepath.Join(path, entry.Name())
			linkTarget := ""
			if target, linkErr := os.Readlink(dir); linkErr == nil {
				linkTarget = target
			}
			// Windows junction 在 DirEntry 上不一定是 IsDir；用 Readlink 兼容链接目录。
			if !entry.IsDir() && linkTarget == "" {
				continue
			}
			if linkTarget != "" && linkTargetMissing(dir, linkTarget) {
				slug := entry.Name()
				_, managed := bySlug[slug]
				found[slug] = true
				result.Scanned++
				result.Entries = append(result.Entries, ipc.AgentDirEntry{
					ID:         target.ID + ":" + slug + ":invalid",
					AgentID:    target.ID,
					AgentName:  target.Name,
					AgentPath:  path,
					Slug:       slug,
					Name:       slug,
					Path:       dir,
					Kind:       "link",
					Status:     "invalid",
					Linked:     false,
					Managed:    managed,
					LinkTarget: linkTarget,
					Detail:     "链接目标目录不存在",
				})
				continue
			}
			meta, err := cache.read(dir)
			if err != nil {
				if errors.Is(err, fsx.ErrNoSkillFile) {
					if linkTarget != "" {
						slug := entry.Name()
						_, managed := bySlug[slug]
						found[slug] = true
						result.Scanned++
						result.Entries = append(result.Entries, ipc.AgentDirEntry{
							ID:         target.ID + ":" + slug + ":foreign",
							AgentID:    target.ID,
							AgentName:  target.Name,
							AgentPath:  path,
							Slug:       slug,
							Name:       slug,
							Path:       dir,
							Kind:       "link",
							Status:     "foreign-link",
							Linked:     false,
							Managed:    managed,
							LinkTarget: linkTarget,
							Detail:     "链接目标存在，但不是技能库中的 Skill 目录",
						})
					}
					continue
				}
				result.Errors = append(result.Errors, ipc.ScanError{Path: dir, Message: err.Error()})
				continue
			}
			found[meta.Slug] = true
			result.Scanned++
			vaultSkill, managed := bySlug[meta.Slug]
			linked := managed && fsx.IsLinkTo(dir, vaultSkill.Path)
			kind := "dir"
			if linkTarget != "" {
				kind = "link"
			}
			status := "unmanaged"
			detail := "Agent 目录中存在，但技能库未收录"
			if managed {
				switch {
				case linked:
					status = "linked"
					detail = "链接指向技能库，仓库更新会即时生效"
				case vaultSkill.ContentHash == meta.Hash:
					status = "copy"
					detail = "内容与技能库一致，但是独立副本"
				default:
					status = "changed"
					detail = "Agent 目录中的内容与技能库不一致"
				}
			}
			if kind == "link" && !linked {
				status = "foreign-link"
				detail = "链接目标存在，但不是技能库中的 Skill 目录"
			}
			result.Entries = append(result.Entries, ipc.AgentDirEntry{
				ID:         target.ID + ":" + meta.Slug + ":" + shortHash(meta.Hash),
				AgentID:    target.ID,
				AgentName:  target.Name,
				AgentPath:  path,
				Slug:       meta.Slug,
				Name:       meta.Name,
				Path:       dir,
				Kind:       kind,
				Status:     status,
				Linked:     linked,
				Managed:    managed,
				Hash:       shortHash(meta.Hash),
				SizeBytes:  meta.SizeBytes,
				LinkTarget: linkTarget,
				Detail:     detail,
			})
			if managed && vaultSkill.ContentHash == meta.Hash {
				result.Same++
			}
			if status == "unmanaged" {
				result.Findings = append(result.Findings, ipc.AgentFinding{
					ID:        target.ID + ":" + meta.Slug + ":" + shortHash(meta.Hash),
					AgentID:   target.ID,
					AgentName: target.Name,
					Slug:      meta.Slug,
					Name:      meta.Name,
					Path:      dir,
					Status:    "unmanaged",
					Hash:      shortHash(meta.Hash),
					SizeBytes: meta.SizeBytes,
					Detail:    detail,
				})
			} else if status == "changed" {
				result.Findings = append(result.Findings, ipc.AgentFinding{
					ID:        target.ID + ":" + meta.Slug + ":" + shortHash(meta.Hash),
					AgentID:   target.ID,
					AgentName: target.Name,
					SkillID:   vaultSkill.ID,
					Slug:      meta.Slug,
					Name:      meta.Name,
					Path:      dir,
					Status:    "changed",
					Hash:      shortHash(meta.Hash),
					SizeBytes: meta.SizeBytes,
					Detail:    detail,
				})
			}
		}

		// .disabled 中的技能仍然属于这个 Agent，只是当前不可用。
		if disabledEntries, readErr := os.ReadDir(filepath.Join(path, agentDisabledDir)); readErr == nil {
			for _, entry := range disabledEntries {
				dir := filepath.Join(path, agentDisabledDir, entry.Name())
				linkTarget := ""
				if target, linkErr := os.Readlink(dir); linkErr == nil {
					linkTarget = target
				}
				if !entry.IsDir() && linkTarget == "" {
					continue
				}
				slug := entry.Name()
				if linkTarget != "" && linkTargetMissing(dir, linkTarget) {
					if found[slug] {
						continue
					}
					_, managed := bySlug[slug]
					found[slug] = true
					result.Scanned++
					result.Entries = append(result.Entries, ipc.AgentDirEntry{
						ID:         target.ID + ":" + slug + ":disabled:invalid",
						AgentID:    target.ID,
						AgentName:  target.Name,
						AgentPath:  path,
						Slug:       slug,
						Name:       slug,
						Path:       dir,
						Kind:       "link",
						Status:     "invalid",
						Linked:     false,
						Managed:    managed,
						Disabled:   true,
						LinkTarget: linkTarget,
						Detail:     "链接目标目录不存在；已在此 Agent 中禁用",
					})
					continue
				}
				meta, readSkillErr := cache.read(dir)
				if readSkillErr != nil {
					if errors.Is(readSkillErr, fsx.ErrNoSkillFile) && linkTarget != "" && !found[slug] {
						_, managed := bySlug[slug]
						found[slug] = true
						result.Scanned++
						result.Entries = append(result.Entries, ipc.AgentDirEntry{
							ID:         target.ID + ":" + slug + ":disabled:foreign",
							AgentID:    target.ID,
							AgentName:  target.Name,
							AgentPath:  path,
							Slug:       slug,
							Name:       slug,
							Path:       dir,
							Kind:       "link",
							Status:     "foreign-link",
							Linked:     false,
							Managed:    managed,
							Disabled:   true,
							LinkTarget: linkTarget,
							Detail:     "链接目标存在，但不是技能库中的 Skill 目录；已在此 Agent 中禁用",
						})
					}
					continue
				}
				if found[meta.Slug] {
					continue
				}
				vaultSkill, managed := bySlug[meta.Slug]
				linked := managed && fsx.IsLinkTo(dir, vaultSkill.Path)
				kind := "dir"
				if linkTarget != "" {
					kind = "link"
				}
				status := "unmanaged"
				detail := "Agent 目录中存在，但技能库未收录"
				if managed {
					switch {
					case linked:
						status = "linked"
						detail = "链接指向技能库，仓库更新会即时生效"
					case vaultSkill.ContentHash == meta.Hash:
						status = "copy"
						detail = "内容与技能库一致，但是独立副本"
					default:
						status = "changed"
						detail = "Agent 目录中的内容与技能库不一致"
					}
				}
				if kind == "link" && !linked {
					status = "foreign-link"
					detail = "链接目标存在，但不是技能库中的 Skill 目录"
				}
				found[meta.Slug] = true
				result.Scanned++
				result.Entries = append(result.Entries, ipc.AgentDirEntry{
					ID:         target.ID + ":" + meta.Slug + ":disabled:" + shortHash(meta.Hash),
					AgentID:    target.ID,
					AgentName:  target.Name,
					AgentPath:  path,
					Slug:       meta.Slug,
					Name:       meta.Name,
					Path:       dir,
					Kind:       kind,
					Status:     status,
					Linked:     linked,
					Managed:    managed,
					Disabled:   true,
					Hash:       shortHash(meta.Hash),
					SizeBytes:  meta.SizeBytes,
					LinkTarget: linkTarget,
					Detail:     "已在此 Agent 中禁用 · " + detail,
				})
			}
		}

		for _, skill := range list {
			if !contains(skill.Agents, target.ID) || found[skill.Slug] {
				continue
			}
			result.Findings = append(result.Findings, ipc.AgentFinding{
				ID:        target.ID + ":" + skill.Slug + ":" + shortHash(skill.ContentHash),
				AgentID:   target.ID,
				AgentName: target.Name,
				SkillID:   skill.ID,
				Slug:      skill.Slug,
				Name:      skill.Name,
				Path:      skill.Slug,
				Status:    "missing",
				Hash:      shortHash(skill.ContentHash),
				SizeBytes: skill.SizeBytes,
				Detail:    "已记录分发关系，但 Agent 目录里找不到对应技能",
			})
		}
	}

	sort.Slice(result.Findings, func(i, j int) bool {
		if result.Findings[i].AgentID != result.Findings[j].AgentID {
			return result.Findings[i].AgentID < result.Findings[j].AgentID
		}
		return result.Findings[i].Slug < result.Findings[j].Slug
	})

	if err := s.reconcileScannedAgentRelations(scannedTargets, req.Targets, result.Entries, bySlug); err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "更新 Agent 分发关系失败", err)
	}
	// 再兜一次底：清掉目标目录已经不存在的记录（跨盘链接被外部删除后常见）。
	// 只在扫描完成后执行，避免扫描中途看到的临时状态被当成失效。
	if err := s.reconcileAgentDistributions(); err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "清理失效分发关系失败", err)
	}
	s.attachDistributionHistory(result.Entries, bySlug)
	return result, nil
}

// attachDistributionHistory 把分发方式与分发时间补到扫描结果上。
//
// 数据来自 skill_agents：对账之后关系已是最终状态，这时取出来的时间才准。
// 库外的条目（未入库）没有关系记录，保持空值。
func (s *Service) attachDistributionHistory(entries []ipc.AgentDirEntry, bySlug map[string]ipc.SkillDTO) {
	if s.conn == nil || len(entries) == 0 {
		return
	}
	type history struct{ mode, installedAt string }
	records := map[string]history{}
	rows, err := s.conn.Query("SELECT agent_id, skill_id, COALESCE(mode,''), COALESCE(installed_at,'') FROM skill_agents")
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var agentID, skillID, mode, installedAt string
		if err := rows.Scan(&agentID, &skillID, &mode, &installedAt); err != nil {
			return
		}
		records[agentID+"\x00"+skillID] = history{mode: mode, installedAt: installedAt}
	}
	if err := rows.Err(); err != nil {
		return
	}
	for i := range entries {
		entry := &entries[i]
		skill, ok := bySlug[entry.Slug]
		if !ok {
			continue
		}
		if rec, ok := records[entry.AgentID+"\x00"+skill.ID]; ok {
			entry.Mode = rec.mode
			entry.InstalledAt = rec.installedAt
		}
	}
}

func linkTargetMissing(dir, link string) bool {
	resolved := link
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(filepath.Dir(dir), resolved)
	}
	_, err := os.Stat(filepath.Clean(resolved))
	return os.IsNotExist(err)
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func shortHash(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}
