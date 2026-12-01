package vault

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/ipc"
)

// ExportSkills 把选中的真实技能目录打包成 zip；内容包含技能目录下的全部文件。
func (s *Service) ExportSkills(req ipc.ExportSkillsRequest) (ipc.ExportResult, error) {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.ExportResult{}, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if len(req.SkillIDs) == 0 {
		return ipc.ExportResult{}, ipc.NewError(ipc.CodeInvalidArg, "请选择要导出的技能")
	}
	name := "xin-skill-vault-skills-" + time.Now().Format("20060102-150405") + ".zip"
	dest, err := application.Get().Dialog.SaveFile().
		SetMessage("导出技能").
		SetFilename(name).
		AddFilter("Zip 压缩包", "*.zip").
		PromptForSingleSelection()
	if err != nil {
		return ipc.ExportResult{}, ipc.Wrap(ipc.CodeIO, "无法打开保存对话框", err)
	}
	if strings.TrimSpace(dest) == "" {
		return ipc.ExportResult{Canceled: true}, nil
	}
	if !strings.HasSuffix(strings.ToLower(dest), ".zip") {
		dest += ".zip"
	}
	if err := s.writeSkillsZip(req.SkillIDs, dest); err != nil {
		return ipc.ExportResult{}, err
	}
	return ipc.ExportResult{Path: dest}, nil
}

func (s *Service) writeSkillsZip(skillIDs []string, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法创建导出目录", err)
	}
	tmp := dest + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法创建导出文件", err)
	}
	ok := false
	defer func() {
		file.Close()
		if !ok {
			os.Remove(tmp)
		}
	}()
	zw := zip.NewWriter(file)
	for _, skillID := range skillIDs {
		var path, slug string
		if err := s.conn.QueryRow("SELECT path, slug FROM skills WHERE id = ?", skillID).Scan(&path, &slug); err != nil {
			return ipc.Wrap(ipc.CodeNotFound, "技能不在技能库："+skillID, err)
		}
		path = filepath.Clean(path)
		if !within(s.paths.Skills, path) || path == filepath.Clean(s.paths.Skills) {
			return ipc.NewError(ipc.CodePermission, "技能路径不在技能库内："+slug)
		}
		err := addTreeToZip(zw, path, slug, func(path string, entry os.DirEntry) bool {
			if entry.IsDir() {
				return entry.Name() == ".git" || entry.Name() == "node_modules"
			}
			return entry.Name() == ".DS_Store"
		})
		if err != nil {
			return ipc.Wrap(ipc.CodeIO, "打包技能失败："+slug, err)
		}
	}
	if err := zw.Close(); err != nil {
		return ipc.Wrap(ipc.CodeIO, "完成导出失败", err)
	}
	if err := file.Close(); err != nil {
		return ipc.Wrap(ipc.CodeIO, "完成导出失败", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return ipc.Wrap(ipc.CodeIO, "保存导出文件失败", err)
	}
	ok = true
	return nil
}
