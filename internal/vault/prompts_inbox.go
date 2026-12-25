package vault

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"xinskillvault/internal/ipc"
)

// 提示词收件箱：给「外部工具（AI 会话、配套 Skill、脚本）」往库里送提示词用。
//
// 为什么要有它：ImportPrompts 需要用户先点一下、选一个目录。而 AI 工具写文件
// 是无人值守的——它没办法弹目录选择框。所以约定一个固定目录
// (~/.xin/prompts-inbox)，外部工具把 .md 写进去，用户在提示词页点一次
// 「导入收件箱」就完成入库，走的仍然是 ImportPrompts 那套规则
// （hash 相同跳过、ID 撞车换新 ID、多版本按 <id>-vN 合并）。
//
// 收件箱是「暂存区」不是「数据源」：导入成功后源文件会被移走（归档到
// .imported 子目录），否则下次还会被扫到、还得再判一次重复。

// PromptInboxDir 返回收件箱的绝对路径。
func (s *Service) PromptInboxDir() string {
	return appdirInboxDir(s.paths.Home)
}

// appdirInboxDir 单独抽出来，供不想依赖 Service 的调用方复用。
func appdirInboxDir(home string) string {
	return filepath.Join(home, ".xin", "prompts-inbox")
}

// GetPromptInboxStatus 统计收件箱里待导入的 .md 数量。
// 只数不带进流程：界面用它决定按钮是「导入收件箱」还是「收件箱为空」。
func (s *Service) GetPromptInboxStatus() (ipc.PromptInboxStatusDTO, error) {
	out := ipc.PromptInboxStatusDTO{Dir: s.PromptInboxDir()}
	info, err := os.Stat(out.Dir)
	if err != nil || !info.IsDir() {
		return out, nil
	}
	out.Exists = true
	count := 0
	// 只数顶层与一级分类目录里的 .md；更深的层级也算 .md 但不是收件箱约定，
	// 一并计入以免「显示 0 但其实有文件」。
	_ = filepath.WalkDir(out.Dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			// 已归档区不计入。
			if path != out.Dir && d.Name() == promptInboxArchiveDir {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".md") {
			count++
		}
		return nil
	})
	out.Count = count
	return out, nil
}

// promptInboxArchiveDir 是导入成功后源文件的去处。
//
// 不直接删除：万一用户想留一份原始稿（比如 AI 写得不好想回看），删了就没法追。
// 放在收件箱内部（.imported/<时间戳>/）而不是系统回收站，是因为这是「处理完的
// 中转站」而不是用户数据本身的删除动作。
const promptInboxArchiveDir = ".imported"

// ImportPromptInbox 把收件箱里的提示词全部导入。
// 复用 ImportPrompts 的全部规则；导入成功后把源文件移到 .imported/<时间戳>/，
// 失败的留在原地等用户修（比如 frontmatter 写坏了）。
func (s *Service) ImportPromptInbox() (ipc.ImportPromptsResult, error) {
	dir := s.PromptInboxDir()
	out := ipc.ImportPromptsResult{Failed: []string{}}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return out, ipc.NewError(ipc.CodeNotFound, "收件箱目录不存在（还没有外部工具往里写过）")
	}
	if countPromptInboxFiles(dir) == 0 {
		return out, ipc.NewError(ipc.CodeNotFound, "收件箱里没有待导入的提示词")
	}

	// 先在原地导入，成功后按文件搬走。用同一套导入实现而不是另写一遍，
	// 保证「目录导入」和「收件箱导入」的规则永远一致。
	// 归档区必须排除：里面是上一轮导入完的稿子，不排除就会反复被导入。
	// 根目录下的文件没有分类语义（目录名 prompts-inbox 不是分类），算未分类。
	merged, handled, err := s.importPromptDir(dir, filepath.Join(dir, promptInboxArchiveDir), uncategorizedPromptCategory)
	if err != nil {
		return merged, err
	}

	// 搬运：只搬导入侧明确处理过的文件（成功 + 判重跳过）。
	// 不靠「再去库里按内容比对一次」来猜——入库时会补 id / version / 时间，
	// 文件哈希必然变了，猜不准。失败的（frontmatter 坏）留在原地。
	if err := s.archiveInboxFiles(dir, handled); err != nil {
		// 归档失败不影响已经完成的导入，但要如实告知。
		return merged, ipc.Wrap(ipc.CodeIO, "提示词已入库，但收件箱归档失败", err)
	}
	return merged, nil
}

// countPromptInboxFiles 数待导入的 .md，跳过归档区。
func countPromptInboxFiles(dir string) int {
	count := 0
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if path != dir && d.Name() == promptInboxArchiveDir {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".md") {
			count++
		}
		return nil
	})
	return count
}

// archiveInboxFiles 把导入侧处理过的源文件移到归档子目录。
//
// files 是 importPromptDir 回报的路径（导入成功 + 判重跳过），
// 不在这里再判断一次——判断逻辑只有一处，避免两套规则走偏。
func (s *Service) archiveInboxFiles(dir string, files []string) error {
	// 只搬确实还在收件箱里的（防拼出目录外的路径）。
	var toMove []string
	for _, path := range files {
		clean := filepath.Clean(path)
		rel, relErr := filepath.Rel(dir, clean)
		if relErr != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if _, statErr := os.Stat(clean); statErr != nil {
			continue
		}
		toMove = append(toMove, clean)
	}
	if len(toMove) == 0 {
		return nil
	}

	batch := filepath.Join(dir, promptInboxArchiveDir, timeStampNow())
	if err := os.MkdirAll(batch, 0o700); err != nil {
		return err
	}
	// 排序后搬，出错时行为确定。
	sort.Strings(toMove)
	for _, src := range toMove {
		// 保留分类层级：<inbox>/<分类>/a.md → .imported/<时间戳>/<分类>/a.md
		rel, relErr := filepath.Rel(dir, src)
		if relErr != nil {
			continue
		}
		dst := filepath.Join(batch, rel)
		if mkErr := os.MkdirAll(filepath.Dir(dst), 0o700); mkErr != nil {
			continue
		}
		if err := os.Rename(src, dst); err != nil {
			// 跨盘或占用时 rename 会失败：退回复制 + 删源。
			if copyErr := copyFileThenRemove(src, dst); copyErr != nil {
				continue
			}
		}
	}
	// 清掉搬空了的分类目录（保留收件箱根与归档区）。
	removeEmptyDirs(dir)
	return nil
}

// timeStampNow 是归档目录名用的时间戳，与导出目录同一格式。
func timeStampNow() string {
	return time.Now().Format("20060102-150405")
}

// copyFileThenRemove 用于跨盘 rename 失败时的退路：复制成功再删源。
//
// 复制失败时源文件必须留着——宁可重复导入一次（hash 会判重），
// 也不能因为搬运失败把用户的稿件弄丢。
func copyFileThenRemove(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, copyErr := io.Copy(out, in); copyErr != nil {
		out.Close()
		_ = os.Remove(dst) // 半截文件不能留
		return copyErr
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return os.Remove(src)
}

// removeEmptyDirs 删掉 dir 下所有空的子目录（不含 dir 本身与归档区）。
func removeEmptyDirs(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || !d.IsDir() || path == dir {
			return nil
		}
		if d.Name() == promptInboxArchiveDir {
			return filepath.SkipDir
		}
		dirs = append(dirs, path)
		return nil
	})
	// 从深到浅删，父目录才有机会变空。
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		_ = os.Remove(d) // 非空会失败，正是我们想要的
	}
}
