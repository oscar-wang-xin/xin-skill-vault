package ipc

// PromptCategoryDTO 是提示词根目录下的一条分类。
type PromptCategoryDTO struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Parent string `json:"parent"`
	Count  int    `json:"count"`
}

// PromptCategoryRequest 新建或重命名分类；空 NewName 表示新建。
type PromptCategoryRequest struct {
	Name    string `json:"name"`
	NewName string `json:"newName"`
}
