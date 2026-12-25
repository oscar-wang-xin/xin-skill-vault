package promptmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"

	"xinskillvault/internal/fsx"
)

// 写盘边界：分类名与标签会拼进目录名或 frontmatter，必须拒绝路径分隔符与控制字符。
const (
	MaxCategoryLen = 80
	MaxTagLen      = 40
	MaxTags        = 30
)

// ValidateCategory 校验分类名是否可以安全用作单层目录名。
func ValidateCategory(category string) (string, error) {
	category = strings.TrimSpace(category)
	if category == "" {
		return Uncategorized, nil
	}
	if len([]rune(category)) > MaxCategoryLen {
		return "", fmt.Errorf("分类名过长（最多 %d 字）", MaxCategoryLen)
	}
	if strings.ContainsAny(category, `\/:*?"<>|`) || category == "." || category == ".." {
		return "", fmt.Errorf("分类名含非法字符")
	}
	for _, r := range category {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("分类名含控制字符")
		}
	}
	return category, nil
}

// ValidateTags 校验并归一化标签列表，去重、去空。
func ValidateTags(tags []string) ([]string, error) {
	out := make([]string, 0, len(tags))
	seen := map[string]bool{}
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if len([]rune(tag)) > MaxTagLen {
			return nil, fmt.Errorf("标签过长（最多 %d 字）", MaxTagLen)
		}
		if strings.ContainsAny(tag, `\/:*?"<>|`) {
			return nil, fmt.Errorf("标签含非法字符: %q", tag)
		}
		for _, r := range tag {
			if r < 0x20 || r == 0x7f {
				return nil, fmt.Errorf("标签含控制字符")
			}
		}
		if !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	if len(out) > MaxTags {
		return nil, fmt.Errorf("标签过多（最多 %d 个）", MaxTags)
	}
	return out, nil
}

// Marshal 把一条提示词版本序列化成主程序同格式的 .md 内容。
//
// 格式必须与 internal/vault.writePromptVersionPinned 完全一致：
// ---\n<yaml frontmatter>\n---\n\n<body>\n
func Marshal(id string, version int, title, category string, tags []string, body, createdAt, updatedAt string, pinned bool) ([]byte, error) {
	if !SafeID(id) {
		return nil, fmt.Errorf("提示词 ID 不合法")
	}
	category, err := ValidateCategory(category)
	if err != nil {
		return nil, err
	}
	tags, err = ValidateTags(tags)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(title) == "" {
		return nil, fmt.Errorf("标题不能为空")
	}
	meta, err := yaml.Marshal(Frontmatter{
		ID: id, Title: strings.TrimSpace(title), Category: category, Tags: tags,
		Version: version, CreatedAt: createdAt, UpdatedAt: updatedAt, Pinned: pinned,
	})
	if err != nil {
		return nil, err
	}
	content := append([]byte("---\n"), meta...)
	content = append(content, []byte("---\n\n"+body+"\n")...)
	return content, nil
}

// WriteAtomic 原子写提示词文件，并在写前后比对哈希：
// 若目标文件在写入期间被改动（例如主程序正在保存），返回 ErrConflict，不覆盖。
//
// 新建（oldHash 为空）时先用 os.Lstat 确认目标不存在（包括符号链接），
// 再由 fsx.WriteFileAtomic 以临时文件 + 重命名落盘；写后读回哈希校验。
func WriteAtomic(path string, content []byte, oldHash string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create prompt dir: %w", err)
	}
	// 写前核对：目标文件的现状必须与调用方读到的一致。
	if oldHash == "" {
		if _, err := os.Lstat(path); err == nil {
			return ErrConflict
		}
	} else {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if HashBytes(raw) != oldHash {
			return ErrConflict
		}
	}
	if err := fsx.WriteFileAtomic(path, content, 0o600); err != nil {
		return err
	}
	// 写后核对：读回内容必须完全一致，否则当作冲突，绝不留下半截或错内容。
	back, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if HashBytes(back) != HashBytes(content) {
		return ErrConflict
	}
	return nil
}

// ErrConflict 表示文件在读取与写入之间被其它进程改动。
var ErrConflict = fmt.Errorf("E_CONFLICT: 提示词文件已被其它进程改动，未覆盖")

// FilePath 返回 <root>/<category>/<id>-v<version>.md 的绝对路径。
//
// root 必须是已清洗的绝对路径，category 已经过 ValidateCategory。
func FilePath(root, category string, id string, version int) (string, error) {
	category, err := ValidateCategory(category)
	if err != nil {
		return "", err
	}
	if !SafeID(id) {
		return "", fmt.Errorf("提示词 ID 不合法")
	}
	if version <= 0 {
		return "", fmt.Errorf("版本号必须大于 0")
	}
	cleanRoot := filepath.Clean(root)
	return filepath.Join(cleanRoot, category, fmt.Sprintf("%s-v%d.md", id, version)), nil
}

var newIDSeq atomic.Uint64

// NewID 生成一个与主程序同格式的新提示词 ID。
func NewID() string {
	return fmt.Sprintf("p_%d_%d", time.Now().UnixNano(), newIDSeq.Add(1))
}
