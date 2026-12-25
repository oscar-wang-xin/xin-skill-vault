package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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
// 与库里已有版本内容完全相同的文件算重复，跳过。
func (s *Service) ImportPrompts(req ipc.ImportPromptsRequest) (ipc.ImportPromptsResult, error) {
	s.beginOp()
	defer s.endOp()
	dir := s.paths.ExpandPath(strings.TrimSpace(req.Dir))
	out, _, err := s.importPromptDir(dir, "", "")
	return out, err
}

// importPromptDir 是 ImportPrompts 的实现主体。
//
// 额外返回「已处理过的源文件路径」（导入成功 + 判定为重复跳过），
// 供收件箱在导入后把这些文件归档；失败的文件不在其中，会留在原地。
// 不能让收件箱自己再按内容哈希去猜哪些该搬：写进库的文件会被补上
// id / version / createdAt，哈希必然与原文件不同，猜不准。
//
// skipAbsDir 不为空时，遍历到这个目录及其子树直接跳过。
// 收件箱用它排除自己刚归档出来的 .imported/，否则归档文件下次又会被当成
// 「新来的提示词」再扫一遍。
//
// rootCategory 是「直接放在 dir 根下的文件」该用的分类。
// 为空时沿用 parsePromptFile 的目录名兜底；收件箱传「未分类」，
// 否则根目录下的文件会被标成分类「prompts-inbox」——那是目录名，不是分类。
func (s *Service) importPromptDir(dir, skipAbsDir, rootCategory string) (ipc.ImportPromptsResult, []string, error) {
	out := ipc.ImportPromptsResult{Failed: []string{}}
	handled := []string{}
	if dir == "" {
		return out, handled, ipc.NewError(ipc.CodeInvalidArg, "请先选择要导入的目录")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return out, handled, ipc.NewError(ipc.CodeNotFound, "导入目录不存在")
	}

	existing, err := s.scanPromptFiles()
	if err != nil {
		return out, handled, ipc.Wrap(ipc.CodeIO, "扫描提示词目录失败", err)
	}
	// 已存在的 ID → 该版本文件哈希，用来判断「导出文件原样再导入」。
	seen := map[string]string{}
	// 内容指纹 → 是否已在库里。外部工具写的文件通常没有 id，
	// 靠文件哈希永远对不上（入库时会补 id/version/时间），
	// 所以判重还要按「标题 + 分类 + 版本 + 正文」比一次。
	seenContent := map[string]bool{}
	existingIDs := map[string]bool{}
	usedIDs := map[string]bool{}
	usedVersions := map[string]bool{}
	for id, versions := range existing {
		existingIDs[id] = true
		usedIDs[id] = true
		for _, v := range versions {
			slot := fmt.Sprintf("%s-v%d", id, v.Version)
			seen[slot] = v.Hash
			usedVersions[slot] = true
			seenContent[promptContentKey(v)] = true
		}
	}
	// 同一提示词的多个版本文件要合并到同一条记录里：
	// 库里原有 ID 冲突时换新 ID，本次导入内改过的 ID 记住映射继续沿用。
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
		// 与 MCP promptIndex.enumerate 同口径：符号链接（文件与目录）一律跳过，
		// 绝不把链接指向的库外文件读进提示词库。
		if entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if skipAbsDir != "" && filepath.Clean(path) == skipAbsDir {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			return nil
		}
		if info, statErr := os.Lstat(path); statErr != nil || info.Mode()&os.ModeSymlink != 0 {
			out.Failed = append(out.Failed, entry.Name())
			return nil
		}
		parsed, err := parsePromptFile(path)
		if err != nil {
			out.Failed = append(out.Failed, entry.Name())
			return nil
		}
		key := fmt.Sprintf("%s-v%d", parsed.ID, parsed.Version)
		// 判重两条路：①同 ID 同版本、文件原样搬回来的（导出再导入）；
		// ②内容一致（标题 + 分类 + 版本 + 正文）的，管它 ID 叫什么。
		if hash, ok := seen[key]; ok && hash == parsed.Hash {
			out.Skipped++
			handled = append(handled, path)
			return nil
		}
		if seenContent[promptContentKey(parsed)] {
			out.Skipped++
			handled = append(handled, path)
			return nil
		}

		id := parsed.ID
		if id == "" {
			id = nextPromptID("p", usedIDs)
		} else if renamed[id] != "" {
			// 这个提示词的其它版本已经导入过，沿用同一个新 ID。
			id = renamed[id]
		}
		// 同一批内相同 id + 版本会被后写的文件覆盖；库里原有 ID 冲突也换新 ID。
		// 同 ID 不同版本仍合并为同一条提示词。
		slotID := fmt.Sprintf("%s-v%d", id, parsed.Version)
		if (existingIDs[parsed.ID] && renamed[parsed.ID] == "") || usedVersions[slotID] {
			fresh := nextPromptID(id, usedIDs)
			usedIDs[fresh] = true
			renamed[parsed.ID] = fresh
			out.Renamed++
			id = fresh
		} else {
			usedIDs[id] = true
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
		// 根目录下的文件且没写 category：用调用方指定的分类，
		// 而不是把「导入源目录的名字」当成分类写进库。
		category := parsed.Category
		if rootCategory != "" && !parsed.CategoryDeclared && filepath.Clean(filepath.Dir(path)) == filepath.Clean(dir) {
			category = rootCategory
		}
		if _, _, err := s.writePromptVersion(id, parsed.Version, parsed.Title, category,
			parsed.Tags, parsed.Body, createdAt, updatedAt); err != nil {
			out.Failed = append(out.Failed, entry.Name())
			return nil
		}
		// 每成功导入一条都回写判重集合：同批后续文件不能覆盖它，也不能重复入库。
		usedIDs[id] = true
		usedVersions[fmt.Sprintf("%s-v%d", id, parsed.Version)] = true
		seen[key] = parsed.Hash
		seenContent[promptContentKey(parsed)] = true
		imported := parsed
		imported.Category = category
		seenContent[promptContentKey(imported)] = true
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
		handled = append(handled, path)
		return nil
	})
	if err != nil {
		return out, handled, ipc.Wrap(ipc.CodeIO, "遍历导入目录失败", err)
	}
	if _, err := s.ListPrompts(); err != nil {
		return out, handled, ipc.Wrap(ipc.CodeDB, "刷新提示词索引失败", err)
	}
	return out, handled, nil
}

// promptContentKey 用「标题 + 分类 + 版本 + 正文」做内容指纹。
//
// 外部工具写的文件通常没有 id / createdAt，入库时会被补上，
// 所以按文件哈希判重永远不命中；只比内容本身才判得出来。
// 用 \x00 分隔，避免「标题末尾撞上分类开头」这类拼串歧义。
func promptContentKey(f promptFile) string {
	return f.Title + "\x00" + f.Category + "\x00" + strconv.Itoa(f.Version) + "\x00" + f.Body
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
