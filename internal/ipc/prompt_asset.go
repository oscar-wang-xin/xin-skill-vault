package ipc

// PromptAssetDTO 是一条提示词「效果附件」的元数据（图片 / 视频 / PDF 等效果样例）。
// 文件本体存在 <数据根>/prompts-assets/<promptId>/ 下，前端经 /__prompt-assets/<id> 取。
type PromptAssetDTO struct {
	ID        string `json:"id"`
	PromptID  string `json:"promptId"`
	Tag       string `json:"tag"`
	FileName  string `json:"fileName"`
	Mime      string `json:"mime"`
	Kind      string `json:"kind"` // image | video | pdf | other
	Size      int64  `json:"size"`
	Note      string `json:"note"`
	CreatedAt string `json:"createdAt"`
	HasThumb  bool   `json:"hasThumb,omitempty"`
}

// AddPromptAssetRequest 新增一个效果附件：DataBase64 是文件内容的 base64（不含 data: 前缀）。
type AddPromptAssetRequest struct {
	PromptID   string `json:"promptId"`
	Tag        string `json:"tag"`
	FileName   string `json:"fileName"`
	DataBase64 string `json:"dataBase64"`
}

// UpdatePromptAssetNoteRequest 改某条效果附件的备注。
type UpdatePromptAssetNoteRequest struct {
	ID   string `json:"id"`
	Note string `json:"note"`
}

// PromptAssetFileDTO 资源服务（/__prompt-assets/<id>）要用的磁盘位置与类型。
type PromptAssetFileDTO struct {
	Path string `json:"path"`
	Mime string `json:"mime"`
}
