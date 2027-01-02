/**
 * 全网常见 AI 编程 Agent / 编辑器清单（预置）。
 *
 * - `icon` 指向 `lib/agent-icons` 里的品牌图标 key；没有品牌图标的用 emoji 兜底
 * - `path` 是该 Agent 存放 skills 的默认目录；真实实现按 os.Stat 检查
 * - 这些只是初始值，设置页里可以改、删、自己加
 */
import type { AgentDir } from "@/lib/types";
import { BRAND_ICONS } from "@/lib/agent-icons";
import { isDetectedPath } from "@/lib/local-detect";

type Row = [id: string, name: string, path: string, icon: string, short: string];

const ROWS: Row[] = [
  // 主流 CLI / 编辑器
  ["claude-code", "Claude Code", "~/.claude/skills", "claudecode", "CC"],
  ["codex", "Codex CLI", "~/.codex/skills", "codex", "CX"],
  ["opencode", "OpenCode", "~/.config/opencode/skills", "opencode", "OC"],
  ["cursor", "Cursor", "~/.cursor/skills", "cursor", "CU"],
  ["windsurf", "Windsurf", "~/.codeium/windsurf/skills", "windsurf", "WS"],
  ["gemini-cli", "Gemini CLI", "~/.gemini/skills", "gemini", "GM"],
  ["copilot", "GitHub Copilot", "~/.copilot/skills", "copilot", "GH"],
  ["cline", "Cline", "~/.cline/skills", "cline", "CL"],
  ["roo-code", "Roo Code", "~/.roo/skills", "🦘", "RC"],
  ["continue", "Continue", "~/.continue/skills", "➡️", "CN"],
  ["aider", "Aider", "~/.aider/skills", "🧩", "AI"],
  ["zed", "Zed", "~/.config/zed/skills", "zed", "ZD"],
  ["amp", "Amp", "~/.amp/skills", "amp", "AM"],
  ["goose", "Goose", "~/.config/goose/skills", "🪿", "GS"],
  ["openhands", "OpenHands", "~/.openhands/skills", "🤲", "OH"],
  ["qwen", "Qwen Code", "~/.qwen/skills", "qwen", "QW"],
  ["kimi", "Kimi CLI（月之暗面）", "~/.kimi/skills", "kimi", "KM"],
  ["iflow", "iFlow CLI", "~/.iflow/skills", "🌊", "IF"],
  ["crush", "Crush", "~/.config/crush/skills", "💥", "CR"],
  ["droid", "Factory Droid", "~/.factory/skills", "🤖", "FD"],
  ["kiro", "Kiro", "~/.kiro/skills", "🪁", "KR"],
  ["trae", "Trae", "~/.trae/skills", "trae", "TR"],
  ["augment", "Augment Code", "~/.augment/skills", "➕", "AG"],
  ["cody", "Sourcegraph Cody", "~/.cody/skills", "🔎", "CO"],
  ["tabnine", "Tabnine", "~/.tabnine/skills", "🔮", "TB"],
  ["jetbrains-ai", "JetBrains AI", "~/.jb-ai/skills", "jetbrains", "JB"],
  ["neovim", "Neovim", "~/.config/nvim/skills", "neovim", "NV"],
  ["mistral", "Mistral Code", "~/.mistral/skills", "mistral", "MS"],
  ["deepseek", "DeepSeek CLI", "~/.deepseek/skills", "deepseek", "DS"],
  ["ollama", "Ollama", "~/.ollama/skills", "ollama", "OL"],
  ["lmstudio", "LM Studio", "~/.lmstudio/skills", "lmstudio", "LM"],
  ["jan", "Jan", "~/.jan/skills", "🧠", "JN"],
  ["huggingface", "Hugging Face CLI", "~/.huggingface/skills", "huggingface", "HF"],
  ["replit", "Replit Agent", "~/.replit/skills", "replit", "RP"],
  ["void", "Void", "~/.void/skills", "🕳️", "VD"],
  ["pearai", "PearAI", "~/.pearai/skills", "🍐", "PA"],
  ["codegeex", "CodeGeeX", "~/.codegeex/skills", "🧭", "CG"],
  ["tabby", "Tabby", "~/.tabby/skills", "📑", "TY"],
  ["refact", "Refact.ai", "~/.refact/skills", "🧪", "RF"],
  ["codeium", "Codeium (legacy)", "~/.codeium/skills", "windsurf", "CD"],
  // 国内常见 / 中文社区的 Agent 与编辑器
  ["magpie", "Magpie", "~/.config/magpie/library", "magpie", "MG"],
  ["pi", "pi", "~/.pi/agent/skills", "π", "PI"],
  ["hermes", "Hermes Agent", "~/.hermes/skills", "🪽", "HM"],
  ["t3code", "T3 Code", "~/.t3code/skills", "t3code", "T3"],
  ["orca", "Orca", "~/.orca/skills", "🐋", "OR"],
  ["lingma", "通义灵码 Lingma", "~/.lingma/skills", "alibaba", "LM"],
  ["comate", "文心快码 Comate", "~/.comate/skills", "baidu", "CM"],
  ["iflycode", "讯飞星火 iFlyCode", "~/.iflycode/skills", "🔥", "XF"],
  ["codearts", "华为 CodeArts", "~/.codearts/skills", "huawei", "CA"],
  ["qoder", "Qoder", "~/.qoder/skills", "🧠", "QD"],
  ["marscode", "豆包 MarsCode", "~/.marscode/skills", "bytedance", "MC"],
  ["zai", "智谱 Z.ai GLM", "~/.zai/skills", "zai", "ZP"],
  ["minimax", "MiniMax Agent", "~/.minimax/skills", "minimax", "MM"],
  ["stepfun", "阶跃 StepFun", "~/.stepfun/skills", "🪜", "SF"],
  ["sensenova", "商汤 SenseNova", "~/.sensenova/skills", "🌀", "SN"],
  ["yi", "零一万物 Yi", "~/.yi/skills", "yi", "YI"],

  // 2026 新增 / 补齐的常见 Agent
  ["grok", "Grok Build", "~/.grok/skills", "grok", "GK"],
  ["warp", "Warp", "~/.warp/skills", "warp", "WP"],
  ["kilo", "Kilo Code", "~/.kilocode/skills", "🧱", "KL"],
  ["vibe", "Mistral Vibe", "~/.vibe/skills", "mistral", "VB"],
  ["devin", "Devin", "~/.config/devin/skills", "🧑‍💻", "DV"],
  ["jules", "Google Jules", "~/.jules/skills", "jules", "JL"],
  ["amazonq", "Amazon Q Developer", "~/.aws/amazonq/skills", "📦", "AQ"],
  ["plandex", "Plandex", "~/.plandex/skills", "🗂️", "PX"],
  ["codebuff", "Codebuff", "~/.codebuff/skills", "🐃", "CF"],
  ["interpreter", "Open Interpreter", "~/.open-interpreter/skills", "💻", "OI"],
  ["sweagent", "SWE-agent", "~/.swe-agent/skills", "🧪", "SW"],
  ["junie", "JetBrains Junie", "~/.junie/skills", "jetbrains", "JN"],
  ["helix", "Helix", "~/.config/helix/skills", "🧬", "HX"],
  ["emacs", "Emacs (gptel)", "~/.emacs.d/skills", "🧵", "EM"],
  ["firebase", "Firebase Studio", "~/.idx/skills", "🔥", "FB"],
  ["wave", "Wave Terminal", "~/.waveterm/skills", "🌊", "WV"],
  ["zencoder", "Zencoder", "~/.zencoder/skills", "⚡", "ZC"],
  ["qodo", "Qodo", "~/.qodo/skills", "qodo", "QD"],
  ["baichuan", "百川智能 Baichuan", "~/.baichuan/skills", "🐟", "BC"],
  ["minicpm", "面壁 MiniCPM", "~/.minicpm/skills", "🪨", "MP"],
  ["tencent-ai", "腾讯云 AI 代码助手", "~/.tencentai/skills", "🐧", "TC"],


  // 本机已内置的这些也列进来，方便改路径；扫描时按路径去重
  ["alma", "Alma", "~/.config/alma/skills", "🌿", "AL"],
  ["workbuddy", "WorkBuddy", "~/.workbuddy/skills", "🛠️", "WB"],
  ["dsh", "DeepSeek Harness", "~/.dsh/skills", "deepseek", "DH"],
  ["codebuddy", "CodeBuddy", "~/.codebuddy/skills", "🤝", "CB"],
  ["cherry", "Cherry Studio", "%APPDATA%/CherryStudio/Data/Skills", "🍒", "CH"],
  // 真实路径由 OpenWrite 自己的配置决定，后端解析后回填；这里是回退值。
  ["openwrite", "OpenWrite", "~/Documents/skills", "✍️", "OW"],
  ["writerx-hermes", "WriterX Hermes", "%APPDATA%/WriterX Hermes/dsh-home/skills", "📖", "WX"],
  ["agents", "Universal", "~/.agents/skills", "🌐", "UN"],
  ["aider-desk", "AiderDesk", "~/.aider-desk/skills", "🧑‍💻", "AD"],
  ["antigravity", "Antigravity", "~/.gemini/config/skills", "🌌", "AN"],
  ["astrbot", "AstrBot", "~/.astrbot/data/skills", "🛸", "AB"],
  ["bob", "IBM Bob", "~/.bob/skills", "🤖", "IB"],
  ["openclaw", "OpenClaw", "~/.openclaw/skills", "🦞", "OX"],
  ["codearts-agent", "CodeArts Agent", "~/.codeartsdoer/skills", "🛠️", "CE"],
  ["codemaker", "Codemaker", "~/.codemaker/skills", "🧱", "CK"],
  ["cortex", "Cortex Code", "~/.snowflake/cortex/skills", "❄️", "CT"],
  ["inference-sh", "inference.sh", "~/.inferencesh/skills", "⚡", "IS"],
  ["kode", "Kode", "~/.kode/skills", "🗂️", "KD"],
  ["moxby", "Moxby", "~/.moxby/skills", "🦊", "MB"],
  ["ona", "Ona", "~/.ona/skills", "🎯", "OA"],
  ["terramind", "Terramind", "~/.terramind/skills", "🧠", "TM"],
  ["tinycloud", "Tinycloud", "~/.tinycloud/skills", "☁️", "TI"],
  ["trae-cn", "Trae CN", "~/.trae-cn/skills", "🇨🇳", "TN"],
  ["neovate", "Neovate", "~/.neovate/skills", "✨", "NE"],
  ["adal", "AdaL", "~/.adal/skills", "🧮", "AZ"],
  ["universal", "Universal (config)", "~/.config/agents/skills", "🌍", "UC"],
  // ADE（多 Agent 工作台）与同类工具
  ["mira", "Mira", "~/.mirasim/skills", "🌠", "MR"],
  ["kettu", "Kettu", "~/.kettu/skills", "🐾", "KT"],
  ["omp", "Oh My Pi", "~/.omp/agent/skills", "🥧", "OP"],
  ["prime-agent", "Prime Agent", "~/.prime/agent/skills", "🪐", "PR"],
  ["muse", "Muse Code", "~/.config/muse/skills", "🎭", "MU"],
  ["zcode", "ZCode（智谱 Z.ai）", "~/.zcode/skills", "🅩", "ZO"],
];

/** 品牌色优先，其次按顺序取一个稳定色 */
const FALLBACK_COLORS = [
  "#111827", "#0E9F74", "#2563EB", "#7C3AED", "#DB2777",
  "#B45309", "#0EA5E9", "#475569", "#16A34A", "#F0610A",
];

export const AGENT_CATALOG: AgentDir[] = ROWS.map(([id, name, path, icon, short], i) => ({
  id,
  name,
  path,
  icon,
  short,
  color: BRAND_ICONS[icon]?.hex || FALLBACK_COLORS[i % FALLBACK_COLORS.length],
  // 本机没找到对应目录的，默认不启用
  enabled: isDetectedPath(path),
  preset: true,
}));

/** 首次使用时放进「自定义」组的两个示例（可以改、可以删） */
export const EXAMPLE_USER_DIRS: AgentDir[] = [
  {
    id: "user-example-private",
    name: "我的私有技能",
    path: "~/my-skills",
    icon: "🌿",
    short: "MY",
    color: "#0E9F74",
    enabled: true,
    kind: "user",
  },
  {
    id: "user-example-team",
    name: "团队共享技能",
    path: "~/team-skills",
    icon: "🤝",
    short: "TM",
    color: "#2563EB",
    enabled: true,
    kind: "user",
  },
];
