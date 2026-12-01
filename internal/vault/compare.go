package vault

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"xinskillvault/internal/ipc"
)

const (
	compareMaxFile   = 256 << 10
	compareMaxTotal  = 2 << 20
	compareMaxFiles  = 500
	compareReadLimit = 8 << 20
)

// CompareSkill 对比技能库与 Agent 目录中的同名技能。
// 文本正文只返回差异文件；相同文件只返回大小与状态，避免无谓的大响应。
func (s *Service) CompareSkill(req ipc.CompareSkillRequest) (ipc.CompareSkillResult, error) {
	s.beginOp()
	defer s.endOp()
	result := ipc.CompareSkillResult{Files: []ipc.CompareFile{}}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	slug := strings.TrimSpace(req.Slug)
	if slug == "" || slug == "." || slug == ".." || filepath.Base(slug) != slug {
		return result, ipc.NewError(ipc.CodeInvalidArg, "非法技能 slug")
	}
	var name, vaultPath string
	if err := s.conn.QueryRow("SELECT name, path FROM skills WHERE slug = ?", slug).Scan(&name, &vaultPath); err != nil {
		return result, ipc.Wrap(ipc.CodeNotFound, "技能不在技能库", err)
	}
	agentRoot, err := s.agentSkillRoot(req.AgentPath)
	if err != nil {
		return result, err
	}
	targetPath := filepath.Join(agentRoot, slug)
	if agentRoot == "" || !within(agentRoot, targetPath) || filepath.Dir(targetPath) != filepath.Clean(agentRoot) {
		return result, ipc.NewError(ipc.CodeInvalidArg, "技能来源不在 Agent 目录内")
	}
	if _, err := os.Stat(vaultPath); err != nil {
		return result, ipc.Wrap(ipc.CodeNotFound, "技能库副本不存在", err)
	}
	if _, err := os.Stat(targetPath); err != nil {
		return result, ipc.Wrap(ipc.CodeNotFound, "Agent 副本不存在", err)
	}

	vaultFiles, err := listRelativeFiles(vaultPath)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "读取技能库副本失败", err)
	}
	targetFiles, err := listRelativeFiles(targetPath)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeIO, "读取 Agent 副本失败", err)
	}

	paths := make([]string, 0, len(vaultFiles)+len(targetFiles))
	seen := make(map[string]bool, len(vaultFiles)+len(targetFiles))
	for _, path := range vaultFiles {
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	for _, path := range targetFiles {
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	if len(paths) > compareMaxFiles {
		paths = paths[:compareMaxFiles]
		result.Truncated = true
	}

	var totalText int64
	for _, path := range paths {
		file := ipc.CompareFile{Path: path}
		vaultFull := filepath.Join(vaultPath, filepath.FromSlash(path))
		targetFull := filepath.Join(targetPath, filepath.FromSlash(path))
		vaultInfo, vaultErr := os.Stat(vaultFull)
		targetInfo, targetErr := os.Stat(targetFull)
		switch {
		case vaultErr == nil && targetErr != nil:
			file.Status = "vault-only"
			file.VaultSize = vaultInfo.Size()
			result.VaultOnly++
		case vaultErr != nil && targetErr == nil:
			file.Status = "target-only"
			file.TargetSize = targetInfo.Size()
			result.TargetOnly++
		case vaultErr == nil && targetErr == nil:
			file.VaultSize = vaultInfo.Size()
			file.TargetSize = targetInfo.Size()
			if vaultInfo.Size() > compareReadLimit || targetInfo.Size() > compareReadLimit {
				file.Status = "changed"
				file.TooLarge = true
				result.Changed++
				result.Files = append(result.Files, file)
				continue
			}
			vaultRaw, err := os.ReadFile(vaultFull)
			if err != nil {
				return result, ipc.Wrap(ipc.CodeIO, "读取技能库文件失败", err)
			}
			targetRaw, err := os.ReadFile(targetFull)
			if err != nil {
				return result, ipc.Wrap(ipc.CodeIO, "读取 Agent 文件失败", err)
			}
			if bytes.Equal(vaultRaw, targetRaw) {
				file.Status = "same"
				result.Same++
				result.Files = append(result.Files, file)
				continue
			}
			file.Status = "changed"
			result.Changed++
			file.Binary = bytes.IndexByte(vaultRaw, 0) >= 0 || bytes.IndexByte(targetRaw, 0) >= 0
			if !file.Binary && totalText < compareMaxTotal {
				if len(vaultRaw) > compareMaxFile || len(targetRaw) > compareMaxFile {
					file.TooLarge = true
				} else {
					file.VaultText = string(vaultRaw)
					file.TargetText = string(targetRaw)
					totalText += int64(len(vaultRaw) + len(targetRaw))
				}
			}
			result.Files = append(result.Files, file)
			continue
		default:
			continue
		}

		// 只在一边存在的文件，也可以给出正文，便于右侧差异列展示。
		full := vaultFull
		if file.Status == "target-only" {
			full = targetFull
		}
		info, err := os.Stat(full)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.Size() > compareReadLimit {
			file.TooLarge = true
			result.Files = append(result.Files, file)
			continue
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		file.Binary = bytes.IndexByte(raw, 0) >= 0
		if !file.Binary && totalText < compareMaxTotal {
			if len(raw) > compareMaxFile {
				file.TooLarge = true
			} else if file.Status == "vault-only" {
				file.VaultText = string(raw)
				totalText += int64(len(raw))
			} else {
				file.TargetText = string(raw)
				totalText += int64(len(raw))
			}
		}
		result.Files = append(result.Files, file)
	}

	result.SkillID = "sk_" + slug
	result.Slug = slug
	result.Name = name
	result.VaultPath = vaultPath
	result.TargetPath = targetPath
	return result, nil
}

func listRelativeFiles(root string) ([]string, error) {
	files := []string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "node_modules" || strings.HasPrefix(entry.Name(), ".xsv-") {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, err
}
