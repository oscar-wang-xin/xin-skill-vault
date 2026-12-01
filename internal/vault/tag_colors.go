package vault

import (
	"regexp"
	"strings"

	"xinskillvault/internal/ipc"
)

var tagColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// ListTagColors 返回用户自定义标签颜色。
func (s *Service) ListTagColors() ([]ipc.TagColorDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	rows, err := s.conn.Query("SELECT tag, color FROM tag_colors ORDER BY tag")
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取标签颜色失败", err)
	}
	defer rows.Close()
	out := make([]ipc.TagColorDTO, 0)
	for rows.Next() {
		var item ipc.TagColorDTO
		if err := rows.Scan(&item.Tag, &item.Color); err != nil {
			return nil, ipc.Wrap(ipc.CodeDB, "解析标签颜色失败", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// SetTagColor 设置标签颜色；空颜色删除自定义颜色。
func (s *Service) SetTagColor(req ipc.SetTagColorRequest) error {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	tag := strings.TrimSpace(req.Tag)
	if tag == "" {
		return ipc.NewError(ipc.CodeInvalidArg, "缺少标签")
	}
	color := strings.TrimSpace(req.Color)
	if color == "" {
		if _, err := s.conn.Exec("DELETE FROM tag_colors WHERE tag = ?", tag); err != nil {
			return ipc.Wrap(ipc.CodeDB, "清除标签颜色失败", err)
		}
		s.audit("tag.color", "", "", "reset "+tag)
		return nil
	}
	if !tagColorPattern.MatchString(color) {
		return ipc.NewError(ipc.CodeInvalidArg, "颜色必须是 #RRGGBB")
	}
	if _, err := s.conn.Exec(`INSERT INTO tag_colors(tag, color) VALUES (?, ?)
ON CONFLICT(tag) DO UPDATE SET color = excluded.color`, tag, color); err != nil {
		return ipc.Wrap(ipc.CodeDB, "保存标签颜色失败", err)
	}
	s.audit("tag.color", "", "", tag+"="+color)
	return nil
}
