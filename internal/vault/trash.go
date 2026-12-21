package vault

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// ListTrashPage 分页列出 .disabled 中停用的技能；只为当前页读取 SKILL.md 和目录大小。
// purgeExpiredTrash 删掉超过保留期的回收站条目。
//
// 保留期按目录 mtime 算（它就是最后一次禁用的时间）；days <= 0 表示永久保留。
// 打开回收站时顺手清理，不需要额外的定时任务。
func (s *Service) purgeExpiredTrash(days int) {
	if days <= 0 {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	entries, err := os.ReadDir(s.paths.DisabledSkills)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(s.paths.DisabledSkills, entry.Name())); err != nil {
			slog.Warn("purge expired trash failed", "name", entry.Name(), "err", err)
		}
	}
}

func (s *Service) ListTrashPage(req ipc.TrashListRequest) (ipc.TrashListResult, error) {
	out := ipc.TrashListResult{Items: []ipc.TrashItemDTO{}}
	s.purgeExpiredTrash(s.configSnapshot().TrashRetentionDays)
	disabled := filepath.Clean(s.paths.DisabledSkills)
	entries, err := os.ReadDir(disabled)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, ipc.Wrap(ipc.CodeIO, "读取回收站失败", err)
	}
	type entry struct {
		name string
		info os.FileInfo
	}
	all := make([]entry, 0, len(entries))
	for _, item := range entries {
		// .disabled 只放技能目录；隐藏目录和普通文件不属于回收站条目。
		if !item.IsDir() || strings.HasPrefix(item.Name(), ".") {
			continue
		}
		info, statErr := item.Info()
		if statErr != nil {
			continue
		}
		all = append(all, entry{name: item.Name(), info: info})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].info.ModTime().Equal(all[j].info.ModTime()) {
			return all[i].name < all[j].name
		}
		return all[i].info.ModTime().After(all[j].info.ModTime())
	})
	out.Total = len(all)
	offset, limit := req.Offset, req.Limit
	if offset < 0 {
		offset = 0
	}
	if offset > len(all) {
		offset = len(all)
	}
	if limit < 0 {
		limit = len(all) - offset
	}
	if limit == 0 {
		limit = 20
	}
	if offset+limit > len(all) {
		limit = len(all) - offset
	}
	for _, it := range all[offset : offset+limit] {
		path := filepath.Join(disabled, it.name)
		item := ipc.TrashItemDTO{Name: it.name, ModifiedAt: it.info.ModTime().UTC().Format(time.RFC3339)}
		item.SizeBytes = treeSize(path)
		if meta, readErr := fsx.ReadSkill(path); readErr == nil {
			item.IsSkill = true
			item.Slug = meta.Slug
			if item.Slug == "" {
				item.Slug = it.name
			}
			item.DisplayName = meta.Name
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// RestoreTrash 把 .disabled 中的技能目录移回技能库并重建索引。
func (s *Service) RestoreTrash(req ipc.RestoreTrashRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return ipc.NewError(ipc.CodeInvalidArg, "非法回收站条目")
	}
	disabled := filepath.Clean(s.paths.DisabledSkills)
	source := filepath.Join(disabled, name)
	info, err := os.Stat(source)
	if err != nil || !info.IsDir() {
		return ipc.NewError(ipc.CodeNotFound, "回收站条目不存在")
	}
	if _, err := fsx.ReadSkill(source); err != nil {
		return ipc.Wrap(ipc.CodeParse, "该条目不是可恢复的技能", err)
	}
	slug := name
	if slug == "" || filepath.Base(slug) != slug {
		return ipc.NewError(ipc.CodeInvalidArg, "无法确定回收站技能名")
	}
	dest := filepath.Join(s.paths.Skills, slug)
	if _, err := os.Stat(dest); err == nil {
		return ipc.NewError(ipc.CodeConflict, "技能库已有同名技能："+slug)
	}
	if err := os.MkdirAll(s.paths.Skills, 0o755); err != nil {
		return ipc.Wrap(ipc.CodeIO, "创建技能库失败", err)
	}
	if err := moveDir(source, dest); err != nil {
		return ipc.Wrap(ipc.CodeIO, "恢复技能失败", err)
	}
	if _, err := s.ScanSkills(); err != nil {
		return ipc.Wrap(ipc.CodeDB, "恢复后重建索引失败", err)
	}
	s.audit("trash.restore", "sk_"+slug, "", "restored="+name)
	return nil
}

// PurgeTrash 从 .disabled 彻底删除选中的停用技能。
// 单项失败不会中断整批操作，失败名会回传给前端。
func (s *Service) PurgeTrash(req ipc.PurgeTrashRequest) (ipc.PurgeTrashResult, error) {
	s.beginOp()
	defer s.endOp()
	out := ipc.PurgeTrashResult{Failed: []string{}}
	// 索引没起来时不能往下走：方法末尾要按路径 DELETE 索引行，
	// nil 连接会直接 panic，而且那之前磁盘已经删掉了，出现「文件没了、索引还在」。
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	disabled := filepath.Clean(s.paths.DisabledSkills)
	for _, raw := range req.Names {
		name := strings.TrimSpace(raw)
		invalid := name == "" || name == "." || name == ".." ||
			filepath.Base(name) != name || strings.ContainsAny(name, `/\\`) ||
			strings.HasPrefix(name, ".")
		if invalid {
			out.Failed = append(out.Failed, raw)
			continue
		}
		target := filepath.Join(disabled, name)
		if _, err := os.Lstat(target); err != nil {
			out.Failed = append(out.Failed, name)
			continue
		}
		if err := removeAgentSkillPath(target); err != nil {
			out.Failed = append(out.Failed, name)
			continue
		}
		// 停用技能在索引里有记录，删除后同步移除，避免刷新前残留幽灵技能。
		if _, err := s.conn.Exec("DELETE FROM skills WHERE path = ?", filepath.Clean(target)); err != nil {
			out.Failed = append(out.Failed, name)
			continue
		}
		out.Removed++
	}
	if out.Removed > 0 {
		s.audit("trash.purge", "", "", fmt.Sprintf("removed=%d failed=%d", out.Removed, len(out.Failed)))
	}
	return out, nil
}

func treeSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if info, infoErr := entry.Info(); infoErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

const (
	trashMetaSuffix = ".meta.json"
	trashMetaDir    = ".meta"
)

type trashItemMeta struct {
	Kind string `json:"kind"`
	Slug string `json:"slug"`
}

func trashMetaPath(trash, entry string) string {
	return filepath.Join(trash, trashMetaDir, entry+trashMetaSuffix)
}

func writeTrashMeta(trash, entry, slug string) error {
	if err := os.MkdirAll(filepath.Join(trash, trashMetaDir), 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(trashItemMeta{Kind: "skill", Slug: slug})
	if err != nil {
		return err
	}
	return os.WriteFile(trashMetaPath(trash, entry), raw, 0o600)
}

// moveSkillToTrash 把技能目录移入回收站，并记录原 slug，避免恢复时误解析数字后缀。
func (s *Service) moveSkillToTrash(path, slug string) (string, error) {
	trash := filepath.Join(s.paths.AppDir, "trash")
	if err := os.MkdirAll(trash, 0o700); err != nil {
		return "", err
	}
	entry := fmt.Sprintf("%s-%d", slug, time.Now().UnixNano())
	dest := filepath.Join(trash, entry)
	if err := moveDir(path, dest); err != nil {
		return "", err
	}
	if err := writeTrashMeta(trash, entry, slug); err != nil {
		// 元数据失败不影响目录移动；恢复时退回字符串解析。
		slog.Warn("write trash metadata failed", "entry", entry, "error", err)
	}
	return dest, nil
}
