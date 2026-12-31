// Package agents 维护 Agent 的项目内技能目录映射。
//
// 全局技能目录由前端清单负责展示；项目分发必须使用同一份 Agent id 事实，
// 因此这里集中维护项目内相对目录，避免再散落在 vault/project_distribute.go。
package agents

import "regexp"

var projectDirs = map[string]string{
	"claude-code":   ".claude",
	"cursor":        ".cursor",
	"opencode":      ".opencode",
	"codex":         ".codex",
	"alma":          ".alma",
	"cherry-studio": ".cherry-studio",
	"cherry":        ".cherry-studio",
	"codebuddy":     ".codebuddy",
	"workbuddy":     ".workbuddy",
	"agents":        ".agents",
	"windsurf":      ".windsurf",
	"gemini-cli":    ".gemini",
	"copilot":       ".github",
	"cline":         ".cline",
	"roo-code":      ".roo",
	"continue":      ".continue",
	"aider":         ".aider",
	"zed":           ".zed",
	"amp":           ".amp",
	"goose":         ".goose",
	"openhands":     ".openhands",
	"qwen":          ".qwen",
	"kimi":          ".kimi",
	"iflow":         ".iflow",
	"crush":         ".crush",
	"droid":         ".factory",
	"kiro":          ".kiro",
	"trae":          ".trae",
	"augment":       ".augment",
	"cody":          ".cody",
	"tabnine":       ".tabnine",
	"warp":          ".warp",
	"grok":          ".grok",
	"qodo":          ".qodo",
	"junie":         ".junie",
	"magpie":        ".magpie",
	"hermes":        ".hermes",
	"jetbrains-ai":  ".jb-ai",
	"neovim":        ".config/nvim",
	"mistral":       ".mistral",
	"deepseek":      ".deepseek",
	"ollama":        ".ollama",
	"lmstudio":      ".lmstudio",
	"jan":           ".jan",
	"huggingface":   ".huggingface",
	"replit":        ".replit",
	"void":          ".void",
	"pearai":        ".pearai",
	"codegeex":      ".codegeex",
	"tabby":         ".tabby",
	"refact":        ".refact",
	"codeium":       ".codeium",
	"t3code":        ".t3code",
	"orca":          ".orca",
	"lingma":        ".lingma",
	"comate":        ".comate",
	"iflycode":      ".iflycode",
	"codearts":      ".codearts",
	"qoder":         ".qoder",
	"marscode":      ".marscode",
	"zai":           ".zai",
	"minimax":       ".minimax",
	"stepfun":       ".stepfun",
	"sensenova":     ".sensenova",
	"yi":            ".yi",
	"kilo":          ".kilocode",
	"vibe":          ".vibe",
	"devin":         ".config/devin",
	"jules":         ".jules",
	"amazonq":       ".aws/amazonq",
	"plandex":       ".plandex",
	"codebuff":      ".codebuff",
	"interpreter":   ".open-interpreter",
	"sweagent":      ".swe-agent",
	"helix":         ".config/helix",
	"emacs":         ".emacs.d",
	"firebase":      ".idx",
	"wave":          ".waveterm",
	"zencoder":      ".zencoder",
	"baichuan":      ".baichuan",
	"minicpm":       ".minicpm",
	"tencent-ai":    ".tencentai",
	"dsh":           ".dsh",
	"mira":          ".mirasim",
	"omp":           ".omp",
	"prime-agent":   ".prime/agent",
}

var safeID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ProjectDir 返回 Project 内的 Agent 配置目录；未知但格式安全的 id 使用 `.<id>`。
func ProjectDir(agentID string) (string, bool) {
	if dir, ok := projectDirs[agentID]; ok {
		return dir, true
	}
	if safeID.MatchString(agentID) {
		return "." + agentID, true
	}
	return "", false
}

// KnownProjectDirs 返回项目内目录映射的副本，供目录页和测试使用。
func KnownProjectDirs() map[string]string {
	out := make(map[string]string, len(projectDirs))
	for id, dir := range projectDirs {
		out[id] = dir
	}
	return out
}
