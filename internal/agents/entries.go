package agents

// CatalogEntry 是 Agent 的展示与全局技能目录信息。
type CatalogEntry struct {
	ID         string
	Name       string
	Path       string
	Icon       string
	Short      string
	ProjectDir string
	// Bins 是判定「已安装」时可用的命令行工具名；留空时只按目录信号判断。
	Bins []string
	// BinNot 排除同名但属于其他程序的命令；默认为空。
	BinNot func(string) bool
}

// Entries 是 Agent 的单一清单；项目目录未在 projectDirs 中时使用 .<id>。
var Entries = []CatalogEntry{
	{ID: "claude-code", Name: "Claude Code", Path: "~/.claude/skills", Icon: "claudecode", Short: "CC", Bins: []string{"claude"}},
	{ID: "codex", Name: "Codex CLI", Path: "~/.codex/skills", Icon: "codex", Short: "CX", Bins: []string{"codex"}},
	{ID: "opencode", Name: "OpenCode", Path: "~/.config/opencode/skills", Icon: "opencode", Short: "OC", Bins: []string{"opencode"}},
	{ID: "cursor", Name: "Cursor", Path: "~/.cursor/skills", Icon: "cursor", Short: "CU", Bins: []string{"cursor-agent"}},
	{ID: "windsurf", Name: "Windsurf", Path: "~/.codeium/windsurf/skills", Icon: "windsurf", Short: "WS"},
	{ID: "gemini-cli", Name: "Gemini CLI", Path: "~/.gemini/skills", Icon: "gemini", Short: "GM", Bins: []string{"gemini"}},
	{ID: "copilot", Name: "GitHub Copilot", Path: "~/.copilot/skills", Icon: "copilot", Short: "GH"},
	{ID: "cline", Name: "Cline", Path: "~/.cline/skills", Icon: "cline", Short: "CL"},
	{ID: "roo-code", Name: "Roo Code", Path: "~/.roo/skills", Icon: "🦘", Short: "RC"},
	{ID: "continue", Name: "Continue", Path: "~/.continue/skills", Icon: "➡️", Short: "CN"},
	{ID: "aider", Name: "Aider", Path: "~/.aider/skills", Icon: "🧩", Short: "AI", Bins: []string{"aider"}},
	{ID: "zed", Name: "Zed", Path: "~/.config/zed/skills", Icon: "zed", Short: "ZD", Bins: []string{"zed"}},
	{ID: "amp", Name: "Amp", Path: "~/.amp/skills", Icon: "amp", Short: "AM", Bins: []string{"amp"}},
	{ID: "goose", Name: "Goose", Path: "~/.config/goose/skills", Icon: "🪿", Short: "GS", Bins: []string{"goose"}},
	{ID: "openhands", Name: "OpenHands", Path: "~/.openhands/skills", Icon: "🤲", Short: "OH", Bins: []string{"openhands"}},
	{ID: "qwen", Name: "Qwen Code", Path: "~/.qwen/skills", Icon: "qwen", Short: "QW", Bins: []string{"qwen"}},
	{ID: "kimi", Name: "Kimi CLI（月之暗面）", Path: "~/.kimi/skills", Icon: "kimi", Short: "KM", Bins: []string{"kimi"}},
	{ID: "iflow", Name: "iFlow CLI", Path: "~/.iflow/skills", Icon: "🌊", Short: "IF", Bins: []string{"iflow"}},
	{ID: "crush", Name: "Crush", Path: "~/.config/crush/skills", Icon: "💥", Short: "CR", Bins: []string{"crush"}},
	{ID: "droid", Name: "Factory Droid", Path: "~/.factory/skills", Icon: "🤖", Short: "FD"},
	{ID: "kiro", Name: "Kiro", Path: "~/.kiro/skills", Icon: "🪁", Short: "KR", Bins: []string{"kiro"}},
	{ID: "trae", Name: "Trae", Path: "~/.trae/skills", Icon: "trae", Short: "TR", Bins: []string{"trae"}},
	{ID: "augment", Name: "Augment Code", Path: "~/.augment/skills", Icon: "➕", Short: "AG", Bins: []string{"auggie"}},
	{ID: "cody", Name: "Sourcegraph Cody", Path: "~/.cody/skills", Icon: "🔎", Short: "CO"},
	{ID: "tabnine", Name: "Tabnine", Path: "~/.tabnine/skills", Icon: "🔮", Short: "TB"},
	{ID: "jetbrains-ai", Name: "JetBrains AI", Path: "~/.jb-ai/skills", Icon: "jetbrains", Short: "JB"},
	{ID: "neovim", Name: "Neovim", Path: "~/.config/nvim/skills", Icon: "neovim", Short: "NV"},
	{ID: "mistral", Name: "Mistral Code", Path: "~/.mistral/skills", Icon: "mistral", Short: "MS", Bins: []string{"mistral"}},
	{ID: "deepseek", Name: "DeepSeek CLI", Path: "~/.deepseek/skills", Icon: "deepseek", Short: "DS", Bins: []string{"deepseek"}},
	{ID: "ollama", Name: "Ollama", Path: "~/.ollama/skills", Icon: "ollama", Short: "OL", Bins: []string{"ollama"}},
	{ID: "lmstudio", Name: "LM Studio", Path: "~/.lmstudio/skills", Icon: "lmstudio", Short: "LM"},
	{ID: "jan", Name: "Jan", Path: "~/.jan/skills", Icon: "🧠", Short: "JN"},
	{ID: "huggingface", Name: "Hugging Face CLI", Path: "~/.huggingface/skills", Icon: "huggingface", Short: "HF"},
	{ID: "replit", Name: "Replit Agent", Path: "~/.replit/skills", Icon: "replit", Short: "RP"},
	{ID: "void", Name: "Void", Path: "~/.void/skills", Icon: "🕳️", Short: "VD"},
	{ID: "pearai", Name: "PearAI", Path: "~/.pearai/skills", Icon: "🍐", Short: "PA"},
	{ID: "codegeex", Name: "CodeGeeX", Path: "~/.codegeex/skills", Icon: "🧭", Short: "CG"},
	{ID: "tabby", Name: "Tabby", Path: "~/.tabby/skills", Icon: "📑", Short: "TY"},
	{ID: "refact", Name: "Refact.ai", Path: "~/.refact/skills", Icon: "🧪", Short: "RF"},
	{ID: "codeium", Name: "Codeium (legacy)", Path: "~/.codeium/skills", Icon: "windsurf", Short: "CD"},
	{ID: "magpie", Name: "Magpie", Path: "~/.config/magpie/library", Icon: "magpie", Short: "MG"},
	{ID: "pi", Name: "pi", Path: "~/.pi/agent/skills", Icon: "π", Short: "PI", Bins: []string{"pi"}},
	{ID: "hermes", Name: "Hermes Agent", Path: "~/.hermes/skills", Icon: "🪽", Short: "HM"},
	{ID: "t3code", Name: "T3 Code", Path: "~/.t3code/skills", Icon: "t3code", Short: "T3"},
	{ID: "orca", Name: "Orca", Path: "~/.orca/skills", Icon: "🐋", Short: "OR"},
	{ID: "lingma", Name: "通义灵码 Lingma", Path: "~/.lingma/skills", Icon: "alibaba", Short: "LM"},
	{ID: "comate", Name: "文心快码 Comate", Path: "~/.comate/skills", Icon: "baidu", Short: "CM"},
	{ID: "iflycode", Name: "讯飞星火 iFlyCode", Path: "~/.iflycode/skills", Icon: "🔥", Short: "XF"},
	{ID: "codearts", Name: "华为 CodeArts", Path: "~/.codearts/skills", Icon: "huawei", Short: "CA"},
	{ID: "qoder", Name: "Qoder", Path: "~/.qoder/skills", Icon: "🧠", Short: "QD"},
	{ID: "marscode", Name: "豆包 MarsCode", Path: "~/.marscode/skills", Icon: "bytedance", Short: "MC"},
	{ID: "zai", Name: "智谱 Z.ai GLM", Path: "~/.zai/skills", Icon: "zai", Short: "ZP"},
	{ID: "minimax", Name: "MiniMax Agent", Path: "~/.minimax/skills", Icon: "minimax", Short: "MM"},
	{ID: "stepfun", Name: "阶跃 StepFun", Path: "~/.stepfun/skills", Icon: "🪜", Short: "SF"},
	{ID: "sensenova", Name: "商汤 SenseNova", Path: "~/.sensenova/skills", Icon: "🌀", Short: "SN"},
	{ID: "yi", Name: "零一万物 Yi", Path: "~/.yi/skills", Icon: "yi", Short: "YI"},
	{ID: "grok", Name: "Grok Build", Path: "~/.grok/skills", Icon: "grok", Short: "GK", Bins: []string{"grok"}},
	{ID: "warp", Name: "Warp", Path: "~/.warp/skills", Icon: "warp", Short: "WP", Bins: []string{"warp"}},
	{ID: "kilo", Name: "Kilo Code", Path: "~/.kilocode/skills", Icon: "🧱", Short: "KL"},
	{ID: "vibe", Name: "Mistral Vibe", Path: "~/.vibe/skills", Icon: "mistral", Short: "VB"},
	{ID: "devin", Name: "Devin", Path: "~/.config/devin/skills", Icon: "🧑‍💻", Short: "DV"},
	{ID: "jules", Name: "Google Jules", Path: "~/.jules/skills", Icon: "jules", Short: "JL"},
	{ID: "amazonq", Name: "Amazon Q Developer", Path: "~/.aws/amazonq/skills", Icon: "📦", Short: "AQ"},
	{ID: "plandex", Name: "Plandex", Path: "~/.plandex/skills", Icon: "🗂️", Short: "PX"},
	{ID: "codebuff", Name: "Codebuff", Path: "~/.codebuff/skills", Icon: "🐃", Short: "CF"},
	{ID: "interpreter", Name: "Open Interpreter", Path: "~/.open-interpreter/skills", Icon: "💻", Short: "OI"},
	{ID: "sweagent", Name: "SWE-agent", Path: "~/.swe-agent/skills", Icon: "🧪", Short: "SW"},
	{ID: "junie", Name: "JetBrains Junie", Path: "~/.junie/skills", Icon: "jetbrains", Short: "JN", Bins: []string{"junie"}},
	{ID: "helix", Name: "Helix", Path: "~/.config/helix/skills", Icon: "🧬", Short: "HX"},
	{ID: "emacs", Name: "Emacs (gptel)", Path: "~/.emacs.d/skills", Icon: "🧵", Short: "EM"},
	{ID: "firebase", Name: "Firebase Studio", Path: "~/.idx/skills", Icon: "🔥", Short: "FB"},
	{ID: "wave", Name: "Wave Terminal", Path: "~/.waveterm/skills", Icon: "🌊", Short: "WV"},
	{ID: "zencoder", Name: "Zencoder", Path: "~/.zencoder/skills", Icon: "⚡", Short: "ZC"},
	{ID: "qodo", Name: "Qodo", Path: "~/.qodo/skills", Icon: "qodo", Short: "QD", Bins: []string{"qodo"}},
	{ID: "baichuan", Name: "百川智能 Baichuan", Path: "~/.baichuan/skills", Icon: "🐟", Short: "BC"},
	{ID: "minicpm", Name: "面壁 MiniCPM", Path: "~/.minicpm/skills", Icon: "🪨", Short: "MP"},
	{ID: "tencent-ai", Name: "腾讯云 AI 代码助手", Path: "~/.tencentai/skills", Icon: "🐧", Short: "TC"},
	{ID: "alma", Name: "Alma", Path: "~/.config/alma/skills", Icon: "🌿", Short: "AL"},
	{ID: "workbuddy", Name: "WorkBuddy", Path: "~/.workbuddy/skills", Icon: "🛠️", Short: "WB"},
	{ID: "dsh", Name: "DeepSeek Harness", Path: "~/.dsh/skills", Icon: "deepseek", Short: "DH", Bins: []string{"dsh"}},
	{ID: "codebuddy", Name: "CodeBuddy", Path: "~/.codebuddy/skills", Icon: "🤝", Short: "CB", Bins: []string{"codebuddy"}},
	{ID: "cherry", Name: "Cherry Studio", Path: "%APPDATA%/CherryStudio/Data/Skills", Icon: "🍒", Short: "CH"},
	// OpenWrite 的技能目录由它自己的配置决定，这里的路径只是回退值；
	// 实际解析见 agents.OpenWriteSkillsPath。
	{ID: "openwrite", Name: "OpenWrite", Path: "~/Documents/skills", Icon: "✍️", Short: "OW"},
	// WriterX Hermes 是 dsh 的桌面封装，DSH_HOME 固定在自己的 userData 下：
	// %APPDATA%/WriterX Hermes/dsh-home，技能目录在其下 skills/。
	{ID: "writerx-hermes", Name: "WriterX Hermes", Path: "%APPDATA%/WriterX Hermes/dsh-home/skills", Icon: "📖", Short: "WX"},
	{ID: "agents", Name: "Universal", Path: "~/.agents/skills", Icon: "🌐", Short: "UN"},
	// 以下 18 项均使用各自独立的全局技能目录。
	// 共享 ~/.agents/skills 的别名与仅支持项目目录的工具不重复列入（由 agents 条目覆盖）。
	{ID: "aider-desk", Name: "AiderDesk", Path: "~/.aider-desk/skills", Icon: "🧑‍💻", Short: "AD"},
	{ID: "antigravity", Name: "Antigravity", Path: "~/.gemini/config/skills", Icon: "🌌", Short: "AN"},
	{ID: "astrbot", Name: "AstrBot", Path: "~/.astrbot/data/skills", Icon: "🛸", Short: "AB"},
	{ID: "bob", Name: "IBM Bob", Path: "~/.bob/skills", Icon: "🤖", Short: "IB"},
	{ID: "openclaw", Name: "OpenClaw", Path: "~/.openclaw/skills", Icon: "🦞", Short: "OX"},
	{ID: "codearts-agent", Name: "CodeArts Agent", Path: "~/.codeartsdoer/skills", Icon: "🛠️", Short: "CE"},
	{ID: "codemaker", Name: "Codemaker", Path: "~/.codemaker/skills", Icon: "🧱", Short: "CK"},
	{ID: "cortex", Name: "Cortex Code", Path: "~/.snowflake/cortex/skills", Icon: "❄️", Short: "CT"},
	{ID: "inference-sh", Name: "inference.sh", Path: "~/.inferencesh/skills", Icon: "⚡", Short: "IS"},
	{ID: "kode", Name: "Kode", Path: "~/.kode/skills", Icon: "🗂️", Short: "KD"},
	{ID: "moxby", Name: "Moxby", Path: "~/.moxby/skills", Icon: "🦊", Short: "MB"},
	{ID: "ona", Name: "Ona", Path: "~/.ona/skills", Icon: "🎯", Short: "OA"},
	{ID: "terramind", Name: "Terramind", Path: "~/.terramind/skills", Icon: "🧠", Short: "TM"},
	{ID: "tinycloud", Name: "Tinycloud", Path: "~/.tinycloud/skills", Icon: "☁️", Short: "TI"},
	{ID: "trae-cn", Name: "Trae CN", Path: "~/.trae-cn/skills", Icon: "🇨🇳", Short: "TN"},
	{ID: "neovate", Name: "Neovate", Path: "~/.neovate/skills", Icon: "✨", Short: "NE"},
	{ID: "adal", Name: "AdaL", Path: "~/.adal/skills", Icon: "🧮", Short: "AZ"},
	{ID: "universal", Name: "Universal (config)", Path: "~/.config/agents/skills", Icon: "🌍", Short: "UC"},
	// ADE（多 Agent 工作台）与同类工具：各自的全局技能目录。
	{ID: "mira", Name: "Mira", Path: "~/.mirasim/skills", Icon: "🌠", Short: "MR"},
	{ID: "kettu", Name: "Kettu", Path: "~/.kettu/skills", Icon: "🐾", Short: "KT"},
	// Oh My Pi 是 pi 的同源分支，另有自己的目录与共享 ~/.agents/skills。
	{ID: "omp", Name: "Oh My Pi", Path: "~/.omp/agent/skills", Icon: "🥧", Short: "OP"},
	{ID: "prime-agent", Name: "Prime Agent", Path: "~/.prime/agent/skills", Icon: "🪐", Short: "PR"},
	{ID: "muse", Name: "Muse Code", Path: "~/.config/muse/skills", Icon: "🎭", Short: "MU"},
	// ZCode（智谱 Z.ai）：个人技能目录 ~/.zcode/skills；项目目录 .zcode/skills。
	{ID: "zcode", Name: "ZCode（智谱 Z.ai）", Path: "~/.zcode/skills", Icon: "🅩", Short: "ZO"},
}
