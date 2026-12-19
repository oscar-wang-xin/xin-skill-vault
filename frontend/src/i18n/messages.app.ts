/**
 * 应用外壳与路由导航的 key-based 文案。
 */
import type { Message } from "./types";

export const appMessages = {
  "app.nav_overview": { zh: "总览", en: "Overview" },
  "app.nav_library": { zh: "技能库", en: "Skill Vault" },
  "app.nav_agent": { zh: "Agent", en: "Agent" },
  "app.nav_market": { zh: "资源", en: "Resources" },
  "app.nav_projects": { zh: "项目", en: "Projects" },
  "app.nav_prompts": { zh: "提示词", en: "Prompts" },
  "app.nav_promptlab": { zh: "提示词优化", en: "Prompt Lab" },
  "app.nav_sessions": { zh: "会话", en: "Sessions" },
  "app.nav_settings": { zh: "设置", en: "Settings" },
  "app.nav_trash": { zh: "回收站", en: "Trash" },
  "app.nav_not_found": { zh: "页面不存在", en: "Page not found" },
  "app.group_workspace": { zh: "工作区", en: "Workspace" },
  "app.group_lab": { zh: "实验", en: "Lab" },
  "app.group_system": { zh: "系统", en: "System" },
  "app.nav_tip": { zh: "{title}（{shortcut}）", en: "{title} ({shortcut})" },
  "app.main_nav": { zh: "主导航", en: "Main navigation" },
  "app.local_vault": { zh: "本地仓库", en: "Local vault" },
  "app.local": { zh: "本地", en: "Local" },
  "app.check_update_tip": { zh: "点击检查更新", en: "Click to check for updates" },
  "app.repo_toggle_open": { zh: "收起仓库信息", en: "Collapse vault info" },
  "app.repo_toggle_closed": { zh: "展开仓库信息：路径、技能数、占用", en: "Expand vault info: path, skills, size" },
  "app.skill_count": { zh: "{count} 个技能", en: "{count} skills" },
  "app.resize_sidebar": { zh: "拖动调整侧栏宽度，双击复位", en: "Drag to resize; double-click to reset" },
  "app.expand_sidebar": { zh: "展开侧边栏", en: "Expand sidebar" },
  "app.collapse_sidebar": { zh: "折叠侧边栏", en: "Collapse sidebar" },
  "app.current_location": { zh: "当前位置", en: "Current location" },
  "app.choose_theme": { zh: "选择主题（6 套预设）", en: "Choose a theme (6 presets)" },
  "app.notifications": { zh: "通知", en: "Notifications" },
  "app.no_notifications": { zh: "暂无系统通知", en: "No system notifications" },
  "app.backend_unavailable": {
    zh: "后端服务不可用，当前数据可能不是最新；修改不会被保存。",
    en: "Backend unavailable; data may be stale and changes will not be saved.",
  },
  "app.retry": { zh: "重试", en: "Retry" },
  "app.close_title": { zh: "关闭 Xin Skill Vault", en: "Close Xin Skill Vault" },
  "app.close_question": {
    zh: "关闭主窗口后要最小化到托盘，还是直接退出？",
    en: "Minimize to the tray or quit the app?",
  },
  "app.remember_choice": { zh: "记住我的选择", en: "Remember my choice" },
  "app.close_hint": {
    zh: "之后可以在「设置 → 通用 → 关闭行为」中修改或取消。",
    en: "Change this later in Settings → General → Close behavior.",
  },
  "app.minimize_to_tray": { zh: "最小化到托盘", en: "Minimize to tray" },
  "app.quit": { zh: "直接退出", en: "Quit" },
  "app.close_save_failed": {
    zh: "无法保存关闭选择，请在设置中检查后端连接",
    en: "Could not save the close choice; check the backend connection in Settings",
  },
  "app.open_skills_ok": { zh: "已在资源管理器中打开技能目录", en: "Opened the skill directory" },
  "app.open_skills_failed": { zh: "无法打开技能目录", en: "Could not open the skill directory" },
} as const satisfies Record<string, Message>;