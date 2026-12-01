package vault

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// ListPrompts 返回提示词及全部版本。
func (s *Service) ListPrompts() ([]ipc.PromptDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	rows, err := s.conn.Query("SELECT id, title, COALESCE(category,''), body, COALESCE(tags,'[]'), version, created_at, updated_at FROM prompts ORDER BY updated_at DESC")
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取提示词失败", err)
	}
	defer rows.Close()
	out := make([]ipc.PromptDTO, 0)
	for rows.Next() {
		var p ipc.PromptDTO
		var tags string
		if err := rows.Scan(&p.ID, &p.Title, &p.Category, &p.Body, &tags, &p.Version, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, ipc.Wrap(ipc.CodeDB, "解析提示词失败", err)
		}
		p.Tags = decodeTags(tags)
		p.Versions = []ipc.PromptVersionDTO{}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "遍历提示词失败", err)
	}
	for i := range out {
		if err := s.loadPromptVersions(&out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) loadPromptVersions(p *ipc.PromptDTO) error {
	rows, err := s.conn.Query(`SELECT tag, title, COALESCE(category,''), COALESCE(tags,'[]'), body, COALESCE(note,''), created_at
FROM prompt_versions WHERE prompt_id = ? ORDER BY created_at DESC`, p.ID)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取提示词版本失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var v ipc.PromptVersionDTO
		var tags string
		if err := rows.Scan(&v.Tag, &v.Title, &v.Category, &tags, &v.Body, &v.Note, &v.At); err != nil {
			return ipc.Wrap(ipc.CodeDB, "解析提示词版本失败", err)
		}
		v.Tags = decodeTags(tags)
		p.Versions = append(p.Versions, v)
	}
	return rows.Err()
}

type promptFrontmatter struct {
	ID        string   `yaml:"id"`
	Title     string   `yaml:"title"`
	Category  string   `yaml:"category"`
	Tags      []string `yaml:"tags"`
	Version   int      `yaml:"version"`
	CreatedAt string   `yaml:"createdAt"`
}

func (s *Service) promptRoot() string {
	root := s.configSnapshot().PromptRoot
	if strings.TrimSpace(root) != "" {
		return root
	}
	return appdir.At(s.paths.Home).Prompts
}

// writePromptVersion 把版本写到 <promptRoot>/<category>/<id>-vN.md。
func (s *Service) writePromptVersion(id string, version int, title, category string, tags []string, body, createdAt string) (string, string, error) {
	root := s.promptRoot()
	dir, err := promptCategoryDir(root, category)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", fmt.Errorf("create prompt dir: %w", err)
	}
	tag := fmt.Sprintf("v%d", version)
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.md", id, tag))
	meta, err := yaml.Marshal(promptFrontmatter{
		ID: id, Title: title, Category: category, Tags: tags, Version: version, CreatedAt: createdAt,
	})
	if err != nil {
		return "", "", err
	}
	content := append([]byte("---\n"), meta...)
	content = append(content, []byte("---\n\n"+body+"\n")...)
	if err := fsx.WriteFileAtomic(path, content, 0o600); err != nil {
		return "", "", fmt.Errorf("write prompt file: %w", err)
	}
	sum := sha256.Sum256(content)
	return path, hex.EncodeToString(sum[:]), nil
}

func promptCategoryDir(root, category string) (string, error) {
	category = strings.TrimSpace(category)
	if category == "" {
		category = "未分类"
	}
	parts := strings.FieldsFunc(category, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		parts = []string{"未分类"}
	}
	for _, part := range parts {
		if part == "." || part == ".." || strings.Contains(part, ":") {
			return "", fmt.Errorf("invalid prompt category: %s", category)
		}
	}
	dir := filepath.Join(append([]string{root}, parts...)...)
	rootAbs, _ := filepath.Abs(root)
	dirAbs, _ := filepath.Abs(dir)
	if dirAbs != rootAbs && !strings.HasPrefix(dirAbs, rootAbs+string(os.PathSeparator)) {
		return "", fmt.Errorf("prompt category escapes root")
	}
	return dir, nil
}

var promptIDSeq atomic.Uint64

// CreatePrompt 新建提示词并写入 v1。
func (s *Service) CreatePrompt(req ipc.CreatePromptRequest) (ipc.PromptDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.PromptDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	title := strings.TrimSpace(req.Title)
	body := strings.TrimSpace(req.Body)
	if title == "" || body == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "标题和正文都不能为空")
	}
	id := fmt.Sprintf("p_%d_%d", time.Now().UnixNano(), promptIDSeq.Add(1))
	now := time.Now().UTC().Format(time.RFC3339)
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}
	tagJSON, _ := json.Marshal(tags)
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "未分类"
	}
	filePath, hash, err := s.writePromptVersion(id, 1, title, category, tags, body, now)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "写入提示词文件失败", err)
	}
	tx, err := s.conn.Begin()
	if err != nil {
		_ = os.Remove(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "开始提示词事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO prompts (id, title, category, body, version, created_at, updated_at, tags, file_path, current_hash)
VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?, ?)`, id, title, category, body, now, now, string(tagJSON), filePath, hash); err != nil {
		_ = os.Remove(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "创建提示词失败", err)
	}
	if _, err := tx.Exec(`INSERT INTO prompt_versions (id, prompt_id, tag, title, category, tags, body, note, created_at, file_path, hash)
VALUES (?, ?, 'v1', ?, ?, ?, ?, '', ?, ?, ?)`, id+"-v1", id, title, category, string(tagJSON), body, now, filePath, hash); err != nil {
		_ = os.Remove(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "写入提示词版本失败", err)
	}
	if err := tx.Commit(); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "提交提示词失败", err)
	}
	out = ipc.PromptDTO{ID: id, Title: title, Category: category, Body: body, Tags: tags, Version: 1, CreatedAt: now, UpdatedAt: now}
	out.Versions = []ipc.PromptVersionDTO{{Tag: "v1", At: now, Title: title, Category: category, Body: body, Tags: tags}}
	return out, nil
}

// UpdatePrompt 追加新版本并更新当前记录。
func (s *Service) UpdatePrompt(req ipc.UpdatePromptRequest) (ipc.PromptDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.PromptDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var currentVersion int
	var createdAt string
	if err := s.conn.QueryRow("SELECT version, created_at FROM prompts WHERE id = ?", req.ID).Scan(&currentVersion, &createdAt); errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词不存在")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取提示词失败", err)
	}
	title := strings.TrimSpace(req.Title)
	body := strings.TrimSpace(req.Body)
	if title == "" || body == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "标题和正文都不能为空")
	}
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "未分类"
	}
	next := currentVersion + 1
	now := time.Now().UTC().Format(time.RFC3339)
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}
	tagJSON, _ := json.Marshal(tags)
	tag := fmt.Sprintf("v%d", next)
	filePath, hash, err := s.writePromptVersion(req.ID, next, title, category, tags, body, now)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "写入提示词文件失败", err)
	}
	tx, err := s.conn.Begin()
	if err != nil {
		_ = os.Remove(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "开始提示词事务失败", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE prompts SET title = ?, category = ?, body = ?, tags = ?, version = ?, updated_at = ?, file_path = ?, current_hash = ? WHERE id = ?",
		title, category, body, string(tagJSON), next, now, filePath, hash, req.ID); err != nil {
		_ = os.Remove(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "更新提示词失败", err)
	}
	if _, err := tx.Exec(`INSERT INTO prompt_versions (id, prompt_id, tag, title, category, tags, body, note, created_at, file_path, hash)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, fmt.Sprintf("%s-%s", req.ID, tag), req.ID, tag, title, category, string(tagJSON), body, req.Note, now, filePath, hash); err != nil {
		_ = os.Remove(filePath)
		return out, ipc.Wrap(ipc.CodeDB, "写入提示词版本失败", err)
	}
	if err := tx.Commit(); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "提交提示词失败", err)
	}
	out = ipc.PromptDTO{ID: req.ID, Title: title, Category: category, Body: body, Tags: tags, Version: next, CreatedAt: createdAt, UpdatedAt: now}
	if err := s.loadPromptVersions(&out); err != nil {
		return out, err
	}
	return out, nil
}

// DeletePromptVersion 删除一个历史版本；若删的是当前版本，自动回退到上一版。
func (s *Service) DeletePromptVersion(req ipc.DeletePromptVersionRequest) (ipc.PromptDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.PromptDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	if req.PromptID == "" || req.Tag == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "缺少提示词或版本")
	}
	var file string
	var createdAt string
	if err := s.conn.QueryRow("SELECT COALESCE(file_path,''), created_at FROM prompt_versions WHERE prompt_id = ? AND tag = ?", req.PromptID, req.Tag).Scan(&file, &createdAt); errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "版本不存在")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取提示词版本失败", err)
	}
	var count int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ?", req.PromptID).Scan(&count); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "统计提示词版本失败", err)
	}
	if count <= 1 {
		return out, ipc.NewError(ipc.CodeInvalidArg, "至少保留一个版本")
	}

	var currentVersion int
	if err := s.conn.QueryRow("SELECT version FROM prompts WHERE id = ?", req.PromptID).Scan(&currentVersion); errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词不存在")
	} else if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取提示词失败", err)
	}

	if file != "" {
		_ = os.Remove(file)
	}
	if _, err := s.conn.Exec("DELETE FROM prompt_versions WHERE prompt_id = ? AND tag = ?", req.PromptID, req.Tag); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "删除提示词版本失败", err)
	}

	if req.Tag == fmt.Sprintf("v%d", currentVersion) {
		var tag, title, category, tags, body, nextFile, nextHash string
		err := s.conn.QueryRow(`SELECT tag, title, COALESCE(category,''), COALESCE(tags,'[]'), body, COALESCE(file_path,''), COALESCE(hash,'')
FROM prompt_versions WHERE prompt_id = ? ORDER BY created_at DESC LIMIT 1`, req.PromptID).
			Scan(&tag, &title, &category, &tags, &body, &nextFile, &nextHash)
		if errors.Is(err, sql.ErrNoRows) {
			return out, ipc.NewError(ipc.CodeDB, "没有可回退的版本")
		}
		if err != nil {
			return out, ipc.Wrap(ipc.CodeDB, "读取回退版本失败", err)
		}
		var version int
		_, _ = fmt.Sscanf(tag, "v%d", &version)
		now := time.Now().UTC().Format(time.RFC3339)
		if _, err := s.conn.Exec("UPDATE prompts SET title = ?, category = ?, body = ?, tags = ?, version = ?, updated_at = ?, file_path = ?, current_hash = ? WHERE id = ?",
			title, category, body, tags, version, now, nextFile, nextHash, req.PromptID); err != nil {
			return out, ipc.Wrap(ipc.CodeDB, "回退提示词版本失败", err)
		}
	}

	list, err := s.ListPrompts()
	if err != nil {
		return out, err
	}
	for _, p := range list {
		if p.ID == req.PromptID {
			return p, nil
		}
	}
	return out, ipc.NewError(ipc.CodeNotFound, "提示词不存在")
}

// DeletePrompt 删除提示词、全部版本文件与记录。
func (s *Service) DeletePrompt(id string) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	rows, err := s.conn.Query("SELECT COALESCE(file_path,'') FROM prompt_versions WHERE prompt_id = ?", id)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取提示词文件失败", err)
	}
	var files []string
	for rows.Next() {
		var file string
		if err := rows.Scan(&file); err != nil {
			rows.Close()
			return ipc.Wrap(ipc.CodeDB, "解析提示词文件失败", err)
		}
		if file != "" {
			files = append(files, file)
		}
	}
	rows.Close()
	res, err := s.conn.Exec("DELETE FROM prompts WHERE id = ?", id)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "删除提示词失败", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ipc.NewError(ipc.CodeNotFound, "提示词不存在")
	}
	for _, file := range files {
		_ = os.Remove(file)
	}
	return nil
}

func decodeTags(raw string) []string {
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil || tags == nil {
		return []string{}
	}
	return tags
}
