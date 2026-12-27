package mcpserver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"xinskillvault/internal/appdir"
)

// Options 是 server 的运行参数，全部由环境变量或调用方显式传入。
//
// 只读配置里的 mcpAllowWrite 单个布尔开关，绝不解析或返回 config.json 的其它内容
// （那里有私有 feed 地址与本机路径）。目录优先由 XIN_HOME 覆盖，与 appdir 保持一致。
type Options struct {
	Home string
	// PromptRoot 覆盖提示词目录；留空则用解析出的 paths.Prompts。
	PromptRoot string
	// Version 填进 serverInfo.version，构建时由 -ldflags 注入。
	Version string
	// ExposeAbsolutePaths 为 true 时返回完整路径；默认遮蔽家目录为 ~。
	ExposeAbsolutePaths bool
	// AllowWrite 显式覆盖 config.json 的 mcpAllowWrite；nil 表示按配置读（默认关）。
	AllowWrite *bool
}

// Server 持有只读数据视图。所有状态在构造时确定，运行期不写盘。
type Server struct {
	opts    Options
	paths   appdir.Paths
	version string
	skills  *skillIndex
	prompts *promptIndex
}

// resolvePaths 解析 MCP 进程的数据目录，XIN_HOME 优先于显式 Home 与用户家目录。
//
// XIN_HOME 与主程序 s.paths.Home 语义一致：便携版指向 <exe目录>/data，
// 非便携版指向用户家目录；layout 由 appdir.ResolveOverride 统一判定。
func resolvePaths(explicitHome string) (appdir.Paths, error) {
	if override := strings.TrimSpace(os.Getenv(appdir.EnvXINHome)); override != "" {
		return appdir.ResolveOverride(override), nil
	}
	if explicitHome != "" {
		return appdir.ResolveOverride(explicitHome), nil
	}
	return appdir.Resolve()
}

// New 构造一个只读 server。
//
// 注意这里刻意不调用 vault.NewService / startupAt，也不 import internal/filelock：
// startupAt 会取 vault.lock 的独占锁，主程序开着时第二个进程必然失败。
func New(opts Options) (*Server, error) {
	paths, err := resolvePaths(opts.Home)
	if err != nil {
		return nil, err
	}
	initLanguage(paths.ConfigFile)
	opts.Home = paths.Home
	promptRoot := strings.TrimSpace(opts.PromptRoot)
	if promptRoot == "" {
		promptRoot = paths.Prompts
	}
	opts.PromptRoot = filepath.Clean(promptRoot)
	if opts.Version == "" {
		opts.Version = "dev"
	}
	skills, err := newSkillIndex(paths.Skills, paths.DisabledSkills)
	if err != nil {
		return nil, err
	}
	prompts, err := newPromptIndex(opts.PromptRoot)
	if err != nil {
		return nil, err
	}
	return &Server{
		opts:    opts,
		paths:   paths,
		version: opts.Version,
		skills:  skills,
		prompts: prompts,
	}, nil
}

// maskPath 按配置遮蔽家目录前缀。
func (s *Server) maskPath(path string) string {
	if s.opts.ExposeAbsolutePaths || path == "" {
		return path
	}
	home := s.opts.Home
	if home != "" && len(path) >= len(home) && strings.EqualFold(path[:len(home)], home) {
		return "~" + path[len(home):]
	}
	return path
}

// tools 返回只读工具；仅当 mcpAllowWrite 打开时附上两个写工具。
func (s *Server) tools() []toolDef {
	all := []toolDef{
		{
			Name:        "list_skills",
			Description: "列出本机技能库中的技能元数据（不含正文）。status 可选 enabled / disabled / all，默认 enabled；tag 可筛选标签；limit 默认 50，上限 200。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status": map[string]any{"type": "string", "enum": []string{"enabled", "disabled", "all"}, "description": "技能启用状态"},
					"tag":    map[string]any{"type": "string", "description": "按标签筛选"},
					"limit":  map[string]any{"type": "integer", "description": "返回条数，默认 50，上限 200"},
					"offset": map[string]any{"type": "integer", "description": "跳过条数"},
				},
			},
		},
		{
			Name:        "search_skills",
			Description: "按关键词搜索技能（名称、描述、SKILL.md 正文），返回命中片段并按相关度排序。query 必填。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "搜索词"},
					"limit": map[string]any{"type": "integer", "description": "返回条数，默认 20，上限 100"},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "get_skill",
			Description: "读取一个技能的 SKILL.md 全文与目录内文件清单。slug 必须是 list_skills 或 search_skills 返回的值。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"slug": map[string]any{"type": "string", "description": "技能 slug"},
				},
				"required": []string{"slug"},
			},
		},
		{
			Name:        "list_prompts",
			Description: "列出提示词库中的提示词（不含正文）。category 与 tag 可筛选；limit 默认 50，上限 200。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"category": map[string]any{"type": "string", "description": "按分类筛选"},
					"tag":      map[string]any{"type": "string", "description": "按标签筛选"},
					"limit":    map[string]any{"type": "integer", "description": "返回条数，默认 50，上限 200"},
					"offset":   map[string]any{"type": "integer", "description": "跳过条数"},
				},
			},
		},
		{
			Name:        "search_prompts",
			Description: "按关键词搜索提示词（标题、分类、标签、正文），返回命中片段。query 必填。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "搜索词"},
					"limit": map[string]any{"type": "integer", "description": "返回条数，默认 20，上限 100"},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "get_prompt",
			Description: "读取一条提示词的正文。支持 id，或 title（可加 category 消歧）。正文取置顶版本，没有置顶则取最高版本号，与主程序浮窗一致。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "提示词 ID"},
					"title":    map[string]any{"type": "string", "description": "提示词标题"},
					"category": map[string]any{"type": "string", "description": "分类，配合 title 消歧"},
				},
			},
		},
		{
			Name:        "list_agents",
			Description: "列出本程序支持的 Agent 目录名称清单；不扫描各 Agent 的会话或数据目录。",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
	return append(all, s.writeTools()...)
}

func (s *Server) callTool(name string, args map[string]any) (any, error) {
	// 写工具统一走开关检查；关闭时既不出现在 tools/list，调用也直接拒绝。
	// 返回的数据仍走下面统一的 content JSON 封装，不另起一套返回格式。
	var (
		data any
		err  error
	)
	if name == "save_prompt" || name == "update_prompt_meta" {
		data, err = s.callWriteTool(name, args)
	} else {
		switch name {
		case "list_skills":
			data, err = s.toolListSkills(args)
		case "search_skills":
			data, err = s.toolSearchSkills(args)
		case "get_skill":
			data, err = s.toolGetSkill(args)
		case "list_prompts":
			data, err = s.toolListPrompts(args)
		case "search_prompts":
			data, err = s.toolSearchPrompts(args)
		case "get_prompt":
			data, err = s.toolGetPrompt(args)
		case "list_agents":
			data, err = s.toolListAgents(args)
		default:
			return nil, fmt.Errorf("E_UNKNOWN_TOOL: 未知工具 %q", name)
		}
	}
	if err != nil {
		return nil, err
	}
	trimmed, truncated := trimToolData(data)
	encoded, err := json.Marshal(trimmed)
	if err != nil {
		return nil, fmt.Errorf("E_INTERNAL: 序列化结果失败: %w", err)
	}
	out := map[string]any{"content": []toolContent{{Type: "text", Text: string(encoded)}}}
	if truncated {
		out["isError"] = false
	}
	return out, nil
}

// trimToolData 在结构层裁剪工具结果，保证 content[0].text 始终是合法 JSON。
//
// 绝不按字节硬切序列化字符串（切点可能落在转义序列或 UTF-8 多字节字符中间）。
// 按顺序缩：长正文 → 列表尾部条目 → 大字段；同时保留 total 等元信息，并打上 truncated 标志。
func trimToolData(data any) (any, bool) {
	raw, err := json.Marshal(data)
	if err != nil || len(raw) <= maxResponseBytes {
		return data, false
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return map[string]any{"truncated": true}, true
	}
	budget := maxResponseBytes - 32 // 留出 ,"truncated":true} 及序列化余量
	encodedLen := func(v any) int {
		b, e := json.Marshal(v)
		if e != nil {
			return 0
		}
		return len(b)
	}

	// 1) 长正文按预算裁剪（按 rune 边界，保证 UTF-8 / JSON 合法）。
	for _, key := range []string{"content", "body", "snippet", "description"} {
		if s, ok := root[key].(string); ok && encodedLen(s) > budget/2 {
			root[key] = fitJSONString(s, budget/2)
		}
	}
	// 2) 列表逐条丢尾部，保留 total 等计数信息。
	for _, key := range []string{"items", "files", "tags"} {
		arr, ok := root[key].([]any)
		if !ok {
			continue
		}
		for len(arr) > 0 && encodedLen(root) > budget {
			arr = arr[:len(arr)-1]
		}
		root[key] = arr
	}
	// 3) 仍超预算则按体积从大到小丢弃非元信息字段。
	protected := map[string]bool{"total": true, "truncated": true, "isError": true, "id": true, "slug": true}
	for encodedLen(root) > budget {
		biggest, size := "", 0
		for k, v := range root {
			if protected[k] {
				continue
			}
			if n := encodedLen(v); n > size {
				biggest, size = k, n
			}
		}
		if biggest == "" {
			break
		}
		delete(root, biggest)
	}
	// 4) 极端情况：只留元信息与截断标志。
	if encodedLen(root) > budget {
		minimal := map[string]any{"truncated": true}
		if total, ok := root["total"]; ok {
			minimal["total"] = total
		}
		root = minimal
	}
	root["truncated"] = true
	return root, true
}

// fitJSONString 把字符串裁到 JSON 序列化后不超过 budget 字节，按 rune 边界裁切。
func fitJSONString(s string, budget int) string {
	if budget < 4 {
		return ""
	}
	runes := []rune(s)
	for len(runes) > 0 {
		b, err := json.Marshal(string(runes))
		if err == nil && len(b) <= budget {
			return string(runes)
		}
		next := len(runes) * 3 / 4
		if next >= len(runes) {
			break
		}
		runes = runes[:next]
	}
	return ""
}

// 参数读取辅助：统一返回 E_INVALID_ARG，便于客户端与测试识别。
func argString(args map[string]any, key string) (string, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("E_INVALID_ARG: %s 必须是字符串", key)
	}
	return strings.TrimSpace(s), nil
}

func argInt(args map[string]any, key string, def, max int) (int, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return def, nil
	}
	n, ok := v.(float64)
	if !ok || n < 0 || n != float64(int(n)) {
		return 0, fmt.Errorf("E_INVALID_ARG: %s 必须是非负整数", key)
	}
	out := int(n)
	if out > max {
		out = max
	}
	return out, nil
}
