package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// ExportPrompts 把提示词导出到目录，保持「分类/版本文件」的结构。
//
// 导出的就是磁盘上的原始 .md：frontmatter、正文、置顶标记都在里面，
// 换一台机器直接导入即可，不依赖数据库。
func (s *Service) ExportPrompts(req ipc.ExportPromptsRequest) (ipc.ExportPromptsResult, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.ExportPromptsResult
	dir := s.paths.ExpandPath(strings.TrimSpace(req.Dir))
	if dir == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "请先选择导出目录")
	}
	if within(dir, s.paths.Skills) || within(dir, s.paths.AppDir) {
		return out, ipc.NewError(ipc.CodePermission, "导出目录不能放在技能库或应用数据目录内")
	}
	// 和备份导出保持同一套边界：盘符根与系统目录不写。
	if isFilesystemRoot(dir) || isSystemPath(dir) {
		return out, ipc.NewError(ipc.CodePermission, "导出目录不能是磁盘根目录或系统目录")
	}

	files, err := s.scanPromptFiles()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "扫描提示词目录失败", err)
	}
	wantedID := strings.TrimSpace(req.ID)
	wantedCategory := strings.TrimSpace(req.Category)
	if wantedID == "" && wantedCategory == "" {
		wantedCategory = "all"
	}

	stamp := time.Now().Format("20060102-150405")
	root := filepath.Join(dir, "xin-prompts-"+stamp)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "创建导出目录失败", err)
	}

	for id, versions := range files {
		for _, v := range versions {
			if wantedID != "" && id != wantedID {
				continue
			}
			if wantedCategory != "" && wantedCategory != "all" && v.Category != wantedCategory {
				continue
			}
			body, err := os.ReadFile(v.FilePath)
			if err != nil {
				return out, ipc.Wrap(ipc.CodeIO, "读取提示词文件失败", err)
			}
			targetDir := filepath.Join(root, safeSegment(v.Category))
			if err := os.MkdirAll(targetDir, 0o700); err != nil {
				return out, ipc.Wrap(ipc.CodeIO, "创建导出子目录失败", err)
			}
			name := fmt.Sprintf("%s-v%d.md", id, v.Version)
			if err := fsx.WriteFileAtomic(filepath.Join(targetDir, name), body, 0o600); err != nil {
				return out, ipc.Wrap(ipc.CodeIO, "写入导出文件失败", err)
			}
			out.Count++
		}
	}
	if out.Count == 0 {
		_ = os.RemoveAll(root)
		return out, ipc.NewError(ipc.CodeNotFound, "没有可导出的提示词")
	}
	out.Path = root
	return out, nil
}

// ImportPrompts 从目录导入提示词。
//
// ID 与库里已有条目冲突时换一个新 ID（旧 ID + 短后缀），不覆盖原有内容；
// 同一 ID 且内容完全相同的文件算重复，跳过。
func (s *Service) ImportPrompts(req ipc.ImportPromptsRequest) (ipc.ImportPromptsResult, error) {
	s.beginOp()
	defer s.endOp()
	out := ipc.ImportPromptsResult{Failed: []string{}}
	dir := s.paths.ExpandPath(strings.TrimSpace(req.Dir))
	if dir == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "请先选择要导入的目录")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return out, ipc.NewError(ipc.CodeNotFound, "导入目录不存在")
	}

	existing, err := s.scanPromptFiles()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "扫描提示词目录失败", err)
	}
	// 已存在的 ID → 该版本内容哈希，用来判断「同一份文件重复导入」。
	seen := map[string]string{}
	existingIDs := map[string]bool{}
	usedIDs := map[string]bool{}
	for id, versions := range existing {
		existingIDs[id] = true
		usedIDs[id] = true
		for _, v := range versions {
			seen[fmt.Sprintf("%s-v%d", id, v.Version)] = v.Hash
		}
	}
	// 同一提示词的多个版本文件要合并到同一条记录里：
	// 只按「库里原有 ID」判断冲突，本次导入内改过的 ID 记住映射继续沿用。
	renamed := map[string]string{}

	// 选错目录（例如整个磁盘）时不能一路遍历到底：超过上限直接中止。
	const maxImportEntries = 20000
	seenEntries := 0
	err = filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		seenEntries++
		if seenEntries > maxImportEntries {
			return fmt.Errorf("目录条目过多（超过 %d 个），请选择只存放提示词的目录", maxImportEntries)
		}
		if walkErr != nil {
			out.Failed = append(out.Failed, path)
			return nil
		}
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			return nil
		}
		parsed, err := parsePromptFile(path)
		if err != nil {
			out.Failed = append(out.Failed, entry.Name())
			return nil
		}
		key := fmt.Sprintf("%s-v%d", parsed.ID, parsed.Version)
		if hash, ok := seen[key]; ok && hash == parsed.Hash {
			out.Skipped++
			return nil
		}

		id := parsed.ID
		switch {
		case id == "":
			id = nextPromptID("p", usedIDs)
			usedIDs[id] = true
		case renamed[id] != "":
			// 这个提示词的其它版本已经导入过，沿用同一个新 ID。
			id = renamed[id]
		case existingIDs[id]:
			fresh := nextPromptID(id, usedIDs)
			usedIDs[fresh] = true
			renamed[parsed.ID] = fresh
			out.Renamed++
			id = fresh
		}

		// ID 会被拼成 <id>-vN.md 写进提示词目录：清洗不过的条目直接跳过，
		// 不能让一个被导入文件的 frontmatter 把文件写到目录之外。
		if !safePromptID(id) {
			out.Failed = append(out.Failed, entry.Name())
			return nil
		}

		createdAt := parsed.CreatedAt
		updatedAt := parsed.UpdatedAt
		if createdAt == "" {
			createdAt = time.Now().UTC().Format(time.RFC3339)
		}
		if updatedAt == "" {
			updatedAt = createdAt
		}
		if _, _, err := s.writePromptVersion(id, parsed.Version, parsed.Title, parsed.Category,
			parsed.Tags, parsed.Body, createdAt, updatedAt); err != nil {
			out.Failed = append(out.Failed, entry.Name())
			return nil
		}
		// 导入保留置顶标记。
		if parsed.Pinned {
			if _, err := s.PinPromptVersion(ipc.PinPromptVersionRequest{
				PromptID: id, Tag: fmt.Sprintf("v%d", parsed.Version), Pinned: true,
			}); err != nil {
				// 置顶失败不影响导入结果，索引刷新时会按文件重新读。
				_ = err
			}
		}
		out.Imported++
		return nil
	})
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "遍历导入目录失败", err)
	}
	if _, err := s.ListPrompts(); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "刷新提示词索引失败", err)
	}
	return out, nil
}

// nextPromptID 在 ID 冲突时生成一个不撞车的新 ID。
func nextPromptID(base string, used map[string]bool) string {
	if base == "" {
		base = "p"
	}
	for i := 2; i < 1000; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !used[candidate] {
			return candidate
		}
	}
	return fmt.Sprintf("%s-%d", base, time.Now().UnixNano())
}

// safeSegment 把分类名变成安全的目录名。
//
// 除了非法字符，还要挡掉「.」「..」与前导点：分类名来自文件 frontmatter，
// 拼进路径时可能把导出写到目标目录之外。
func safeSegment(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Trim(name, ". ")
	if name == "" {
		return "未分类"
	}
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	return replacer.Replace(name)
}
