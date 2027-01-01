package vault

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	// 图片解码器：缩略图用。
	_ "image/gif"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"xinskillvault/internal/ipc"
)

const (
	// maxPromptAssetSize 单个效果附件的大小上限：50MB。
	maxPromptAssetSize = 50 << 20
	// maxPromptAssetsPerPrompt 每个提示词最多的效果附件数量。
	maxPromptAssetsPerPrompt = 20
	// promptAssetThumbSize 图片缩略图的最长边（像素）。
	promptAssetThumbSize = 360
	// promptAssetThumbSuffix 缩略图文件名后缀，和原件放在同一目录。
	promptAssetThumbSuffix = ".thumb.jpg"
)

// promptAssetKinds 已知扩展名 → 分类 + MIME。分类决定前端怎么预览：
// image 缩略图/放大，video 播放器，pdf 内嵌阅读，other 只给文件卡。
var promptAssetKinds = map[string]struct {
	Kind string
	Mime string
}{
	".png":  {"image", "image/png"},
	".jpg":  {"image", "image/jpeg"},
	".jpeg": {"image", "image/jpeg"},
	".webp": {"image", "image/webp"},
	".gif":  {"image", "image/gif"},
	".bmp":  {"image", "image/bmp"},
	".mp4":  {"video", "video/mp4"},
	".m4v":  {"video", "video/mp4"},
	".webm": {"video", "video/webm"},
	".mov":  {"video", "video/quicktime"},
	".pdf":  {"pdf", "application/pdf"},
}

// promptAssetKindOf 按文件名判断附件分类与 MIME；未知扩展名归 other。
func promptAssetKindOf(fileName string) (kind, mimeType string) {
	ext := strings.ToLower(filepath.Ext(fileName))
	if k, ok := promptAssetKinds[ext]; ok {
		return k.Kind, k.Mime
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return "other", t
	}
	return "other", "application/octet-stream"
}

// promptAssetExtOf 取存储用的扩展名：只留小写字母数字，最多 8 位，其余用 .bin。
func promptAssetExtOf(fileName string) string {
	ext := strings.ToLower(filepath.Ext(fileName))
	clean := ""
	for _, r := range ext {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			clean += string(r)
		}
	}
	if clean == "" || len(clean) > 8 {
		return ".bin"
	}
	return "." + clean
}

// promptAssetsRoot 效果附件根目录：~/.xin/prompts-assets（便携版 <data>/prompts-assets）。
func (s *Service) promptAssetsRoot() string {
	if s.paths.PromptAssets != "" {
		return s.paths.PromptAssets
	}
	return filepath.Join(s.paths.Home, ".xin", "prompts-assets")
}

func promptAssetDir(root, promptID string) string {
	return filepath.Join(root, promptID)
}

// ListPromptAssets 列出某个提示词的全部效果附件（所有版本，按创建时间正序）。
func (s *Service) ListPromptAssets(promptID string) ([]ipc.PromptAssetDTO, error) {
	out := []ipc.PromptAssetDTO{}
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	promptID = strings.TrimSpace(promptID)
	if promptID == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "缺少提示词 id")
	}
	rows, err := s.conn.Query(`SELECT id, prompt_id, tag, file_name, stored, mime, kind, size, note, created_at
FROM prompt_assets WHERE prompt_id = ? ORDER BY created_at, id`, promptID)
	if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取效果附件失败", err)
	}
	defer rows.Close()
	dir := promptAssetDir(s.promptAssetsRoot(), promptID)
	for rows.Next() {
		var a ipc.PromptAssetDTO
		var stored string
		if err := rows.Scan(&a.ID, &a.PromptID, &a.Tag, &a.FileName, &stored, &a.Mime, &a.Kind, &a.Size, &a.Note, &a.CreatedAt); err != nil {
			return out, ipc.Wrap(ipc.CodeDB, "解析效果附件失败", err)
		}
		if a.Kind == "image" {
			if info, err := os.Stat(filepath.Join(dir, stored+promptAssetThumbSuffix)); err == nil && !info.IsDir() {
				a.HasThumb = true
			}
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "遍历效果附件失败", err)
	}
	return out, nil
}

// newPromptAssetID 生成附件 id（时间戳 + 随机 4 字节，防同纳秒碰撞）。
func newPromptAssetID() string {
	var buf [4]byte
	_, _ = rand.Read(buf[:])
	return fmt.Sprintf("pa_%d_%s", time.Now().UnixNano(), hex.EncodeToString(buf[:]))
}

// AddPromptAsset 给某个提示词的某个版本新增一条效果附件。DataBase64 是文件内容的
// base64；写盘后给图片生成缩略图（<id>.thumb.jpg）。单个 ≤ 50MB，最多可添加 20 个附件。
func (s *Service) AddPromptAsset(req ipc.AddPromptAssetRequest) (ipc.PromptAssetDTO, error) {
	s.beginOp()
	defer s.endOp()
	var out ipc.PromptAssetDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	promptID := strings.TrimSpace(req.PromptID)
	tag := strings.TrimSpace(req.Tag)
	if promptID == "" || tag == "" {
		return out, ipc.NewError(ipc.CodeInvalidArg, "缺少提示词或版本")
	}
	var exists int
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM prompts WHERE id = ?", promptID).Scan(&exists); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取提示词失败", err)
	}
	if exists == 0 {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词不存在")
	}
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM prompt_versions WHERE prompt_id = ? AND tag = ?", promptID, tag).Scan(&exists); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取提示词版本失败", err)
	}
	if exists == 0 {
		return out, ipc.NewError(ipc.CodeNotFound, "提示词版本不存在")
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.DataBase64))
	if err != nil {
		return out, ipc.NewError(ipc.CodeInvalidArg, "附件内容不是有效的 base64")
	}
	if len(raw) == 0 {
		return out, ipc.NewError(ipc.CodeInvalidArg, "附件内容为空")
	}
	if len(raw) > maxPromptAssetSize {
		return out, ipc.NewError(ipc.CodeInvalidArg, "单个效果附件不能超过 50MB")
	}
	if err := s.conn.QueryRow("SELECT COUNT(*) FROM prompt_assets WHERE prompt_id = ?", promptID).Scan(&exists); err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取效果附件失败", err)
	}
	if exists >= maxPromptAssetsPerPrompt {
		return out, ipc.NewError(ipc.CodeInvalidArg, fmt.Sprintf("最多可添加%d个附件", maxPromptAssetsPerPrompt))
	}

	fileName := strings.TrimSpace(filepath.Base(strings.ReplaceAll(req.FileName, "\\", "/")))
	if fileName == "" || fileName == "." || fileName == "/" {
		fileName = "附件"
	}
	kind, mimeType := promptAssetKindOf(fileName)
	id := newPromptAssetID()
	stored := id + promptAssetExtOf(fileName)
	dir := promptAssetDir(s.promptAssetsRoot(), promptID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "创建效果附件目录失败", err)
	}
	fullPath := filepath.Join(dir, stored)
	if err := os.WriteFile(fullPath, raw, 0o600); err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "写入效果附件失败", err)
	}
	hasThumb := false
	if kind == "image" {
		hasThumb = makePromptAssetThumb(fullPath, fullPath+promptAssetThumbSuffix)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.conn.Exec(`INSERT INTO prompt_assets (id, prompt_id, tag, file_name, stored, mime, kind, size, note, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', ?)`, id, promptID, tag, fileName, stored, mimeType, kind, len(raw), now); err != nil {
		_ = os.Remove(fullPath)
		_ = os.Remove(fullPath + promptAssetThumbSuffix)
		return out, ipc.Wrap(ipc.CodeDB, "保存效果附件失败", err)
	}
	return ipc.PromptAssetDTO{
		ID:        id,
		PromptID:  promptID,
		Tag:       tag,
		FileName:  fileName,
		Mime:      mimeType,
		Kind:      kind,
		Size:      int64(len(raw)),
		CreatedAt: now,
		HasThumb:  hasThumb,
	}, nil
}

// UpdatePromptAssetNote 改某条效果附件的备注（最多 500 字）。
func (s *Service) UpdatePromptAssetNote(req ipc.UpdatePromptAssetNoteRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	note := strings.TrimSpace(req.Note)
	if rs := []rune(note); len(rs) > 500 {
		note = string(rs[:500])
	}
	res, err := s.conn.Exec("UPDATE prompt_assets SET note = ? WHERE id = ?", note, req.ID)
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "保存效果附件备注失败", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ipc.NewError(ipc.CodeNotFound, "效果附件不存在")
	}
	return nil
}

// DeletePromptAsset 删除一条效果附件：先删文件（原件 + 缩略图）再删索引。
func (s *Service) DeletePromptAsset(id string) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var promptID, stored string
	err := s.conn.QueryRow("SELECT prompt_id, stored FROM prompt_assets WHERE id = ?", strings.TrimSpace(id)).Scan(&promptID, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		return ipc.NewError(ipc.CodeNotFound, "效果附件不存在")
	}
	if err != nil {
		return ipc.Wrap(ipc.CodeDB, "读取效果附件失败", err)
	}
	dir := promptAssetDir(s.promptAssetsRoot(), promptID)
	_ = os.Remove(filepath.Join(dir, stored))
	_ = os.Remove(filepath.Join(dir, stored+promptAssetThumbSuffix))
	if _, err := s.conn.Exec("DELETE FROM prompt_assets WHERE id = ?", id); err != nil {
		return ipc.Wrap(ipc.CodeDB, "删除效果附件失败", err)
	}
	tryRemoveEmptyDir(dir)
	return nil
}

// OpenPromptAsset 用系统默认程序打开效果附件的原件（视频/PDF/其他格式的兜底预览）。
func (s *Service) OpenPromptAsset(id string) error {
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	f, err := s.PromptAssetFile(id, false)
	if err != nil {
		return err
	}
	if _, err := os.Stat(f.Path); err != nil {
		return ipc.Wrap(ipc.CodeNotFound, "效果附件文件不存在", err)
	}
	return openFileDefault(f.Path)
}

// PromptAssetFile 资源服务（/__prompt-assets/<id>[?thumb=1]）用：返回磁盘路径与 MIME。
func (s *Service) PromptAssetFile(id string, thumb bool) (ipc.PromptAssetFileDTO, error) {
	var out ipc.PromptAssetFileDTO
	if s.conn == nil {
		return out, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	var promptID, stored, kind, mimeType string
	err := s.conn.QueryRow("SELECT prompt_id, stored, kind, mime FROM prompt_assets WHERE id = ?", strings.TrimSpace(id)).Scan(&promptID, &stored, &kind, &mimeType)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ipc.NewError(ipc.CodeNotFound, "效果附件不存在")
	}
	if err != nil {
		return out, ipc.Wrap(ipc.CodeDB, "读取效果附件失败", err)
	}
	dir := promptAssetDir(s.promptAssetsRoot(), promptID)
	if thumb {
		if kind != "image" {
			return out, ipc.NewError(ipc.CodeNotFound, "没有缩略图")
		}
		p := filepath.Join(dir, stored+promptAssetThumbSuffix)
		if _, err := os.Stat(p); err != nil {
			return out, ipc.NewError(ipc.CodeNotFound, "缩略图不存在")
		}
		return ipc.PromptAssetFileDTO{Path: p, Mime: "image/jpeg"}, nil
	}
	return ipc.PromptAssetFileDTO{Path: filepath.Join(dir, stored), Mime: mimeType}, nil
}

// deletePromptAssetsWhere 删除某提示词（tag 为空）或它的某个版本（tag 非空）的全部效果附件：
// 先删文件，再删索引。删除失败不报错（附件是附属物，不该挡住提示词删除）。
func (s *Service) deletePromptAssetsWhere(promptID, tag string) {
	if s.conn == nil {
		return
	}
	query := "SELECT id, stored FROM prompt_assets WHERE prompt_id = ?"
	args := []any{promptID}
	if tag != "" {
		query += " AND tag = ?"
		args = append(args, tag)
	}
	rows, err := s.conn.Query(query, args...)
	if err != nil {
		return
	}
	type row struct{ id, stored string }
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.stored); err == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	dir := promptAssetDir(s.promptAssetsRoot(), promptID)
	for _, r := range list {
		_ = os.Remove(filepath.Join(dir, r.stored))
		_ = os.Remove(filepath.Join(dir, r.stored+promptAssetThumbSuffix))
	}
	if tag == "" {
		for _, r := range list {
			_, _ = s.conn.Exec("DELETE FROM prompt_assets WHERE id = ?", r.id)
		}
		if len(list) > 0 {
			_ = os.RemoveAll(dir)
		}
		return
	}
	for _, r := range list {
		_, _ = s.conn.Exec("DELETE FROM prompt_assets WHERE id = ?", r.id)
	}
	tryRemoveEmptyDir(dir)
}

// tryRemoveEmptyDir 目录空了就顺手删掉（不递归、不报错）。
func tryRemoveEmptyDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) == 0 {
		_ = os.Remove(dir)
	}
}

// makePromptAssetThumb 给图片生成缩略图（白底、最长边 ≤ promptAssetThumbSize 的 JPEG）。
// 解码不了的图片（损坏 / 不支持的格式）返回 false，前端退回占位图。
func makePromptAssetThumb(srcPath, dstPath string) bool {
	f, err := os.Open(srcPath)
	if err != nil {
		return false
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return false
	}
	scale := 1.0
	if w > promptAssetThumbSize || h > promptAssetThumbSize {
		scale = float64(promptAssetThumbSize) / float64(w)
		if sh := float64(promptAssetThumbSize) / float64(h); sh < scale {
			scale = sh
		}
	}
	tw, th := int(float64(w)*scale), int(float64(h)*scale)
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	// 白底：透明 PNG 截图缩小时不至于变黑。
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	out, err := os.Create(dstPath)
	if err != nil {
		return false
	}
	defer out.Close()
	if err := jpeg.Encode(out, dst, &jpeg.Options{Quality: 78}); err != nil {
		_ = os.Remove(dstPath)
		return false
	}
	return true
}

// openFileDefault 用系统默认程序打开一个文件。
func openFileDefault(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", filepath.Clean(path))
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法打开效果附件", err)
	}
	return nil
}
