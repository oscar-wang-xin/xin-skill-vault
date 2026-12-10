package vault

import (
	"path/filepath"

	"xinskillvault/internal/agents"
	"xinskillvault/internal/ipc"
)

// DiscoverAgentDirs 扫描本机，找出所有像技能目录的路径。
//
// 与 GetAgentCatalog 的区别：那边只按内置清单逐项判定「装没装」，
// 这里反过来从磁盘找，能发现清单里没收录的 Agent。结果标注 Known，
// 前端只展示 Known=false 的部分作为「可添加」。
func (s *Service) DiscoverAgentDirs() []ipc.DiscoveredAgentDirDTO {
	// 技能库本身与应用数据目录不是 Agent：扫描时排除，免得用户把分发源当成目标。
	found := agents.DiscoverSkipping(s.paths.Home, s.paths.Skills, s.paths.AppDir)

	// 内置清单：按绝对路径索引，命中时带回 id 与规范名字。
	presetByPath := make(map[string]agents.CatalogEntry, len(agents.Entries))
	for _, entry := range agents.Entries {
		path := entry.Path
		if entry.ID == "cherry" {
			path = agents.CherrySkillsPath(s.paths.Home, s.paths.ExpandPath(entry.Path))
		} else {
			path = s.paths.ExpandPath(entry.Path)
		}
		presetByPath[filepath.Clean(path)] = entry
	}

	// 用户已在配置里登记的目录（含自定义项）。
	knownUser := make(map[string]bool, 16)
	if state, err := s.GetAgentDirState(); err == nil {
		for _, dir := range state.User {
			knownUser[filepath.Clean(s.paths.ExpandPath(dir.Path))] = true
		}
	}

	out := make([]ipc.DiscoveredAgentDirDTO, 0, len(found))
	for _, item := range found {
		clean := filepath.Clean(item.Path)
		dto := ipc.DiscoveredAgentDirDTO{
			Path:   item.Path,
			Root:   item.Root,
			Name:   item.Named(),
			Count:  item.Count,
			Sample: item.Sample,
		}
		if entry, ok := presetByPath[clean]; ok {
			dto.Known = true
			dto.PresetID = entry.ID
			dto.Name = entry.Name
		} else if knownUser[clean] {
			dto.Known = true
		}
		out = append(out, dto)
	}
	return out
}
