package ipc

// TrashItemDTO 是回收站里的一个顶层条目。
type TrashItemDTO struct {
	Name        string `json:"name"`
	Slug        string `json:"slug,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	IsSkill     bool   `json:"isSkill"`
	SizeBytes   int64  `json:"sizeBytes"`
	ModifiedAt  string `json:"modifiedAt"`
}

// RestoreTrashRequest 恢复一个回收站条目。
type RestoreTrashRequest struct {
	Name string `json:"name"`
}

// TrashListRequest 分页读取回收站；Limit=-1 表示全部。
type TrashListRequest struct {
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
}

// TrashListResult 返回当前页与总条数。
type TrashListResult struct {
	Items []TrashItemDTO `json:"items"`
	Total int            `json:"total"`
}

// PurgeTrashRequest 从磁盘彻底删除选中的回收站条目。
type PurgeTrashRequest struct {
	Names []string `json:"names"`
}

// PurgeTrashResult 返回实际删除数与失败条目名。
type PurgeTrashResult struct {
	Removed int      `json:"removed"`
	Failed  []string `json:"failed"`
}
