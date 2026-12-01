/**
 * 本机目录探测。
 *
 * 桌面端由 Go 服务读取文件系统并返回结果；当前保留一份开发用清单，
 * 用于让「没找到目录的默认不启用」在界面开发阶段可见。
 */
export const LOCAL_PRESENT = new Set<string>([
  "~/.xin/skills",
  "~/.claude/skills",
  "~/.codex/skills",
  "~/.cursor/skills",
  "~/.config/opencode/skills",
  "~/.config/magpie/library",
  "~/.agents/skills",
  "~/.qwen/skills",
  "~/.trae/skills",
  "~/.grok/skills",
  "~/.warp/skills",
  "~/.qodo/skills",
  "~/.junie/skills",
  "~/my-skills",
  "~/team-skills",
]);

/** 开发阶段的目录探测；桌面端由 Go 服务返回真实结果。 */
export const isDetectedPath = (path: string): boolean => LOCAL_PRESENT.has(path.trim());
