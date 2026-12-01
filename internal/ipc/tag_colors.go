package ipc

// TagColorDTO 是用户自定义的标签颜色。
type TagColorDTO struct {
	Tag   string `json:"tag"`
	Color string `json:"color"`
}

// SetTagColorRequest 设置/清除一个标签的颜色；Color 为空表示恢复默认。
type SetTagColorRequest struct {
	Tag   string `json:"tag"`
	Color string `json:"color"`
}
