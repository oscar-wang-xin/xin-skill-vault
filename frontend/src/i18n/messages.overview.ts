/**
 * 总览页的 key-based 文案。
 * 版本说明列表属于发布内容（随版本变化），暂不进入目录。
 */
import type { Message } from "./types";

export const overviewMessages = {
  "onboarding.title": { zh: "第一次使用", en: "Getting started" },
  "onboarding.dismiss": { zh: "不再显示", en: "Dismiss" },
  "onboarding.step_library": {
    zh: "把已有技能放进技能库，或从市场安装；也可以从 Agent 目录导入。",
    en: "Put your skills into the vault, or install them from the market. Importing from an Agent directory works too.",
  },
  "onboarding.step_agents": {
    zh: "在 Agent 页确认探测到的工具目录，需要时手动添加。",
    en: "Check the detected tool directories on the Agent page, add more by hand if needed.",
  },
  "onboarding.step_scan": {
    zh: "扫一遍确认技能数与分发关系；之后每次启动都会自动扫。",
    en: "Run a scan to confirm the counts; later starts scan automatically.",
  },
  "onboarding.open_settings": { zh: "去设置", en: "Settings" },
  "onboarding.open_agents": { zh: "看 Agent", en: "Agents" },
  "onboarding.open_library": { zh: "去技能库", en: "Open the vault" },
  "overview.stat_library": { zh: "技能库", en: "Skill Vault" },
  "overview.stat_distributed": { zh: "已分发", en: "Distributed" },
  "overview.stat_updatable": { zh: "可更新", en: "Updatable" },
  "overview.stat_volume": { zh: "仓库体积", en: "Vault size" },
  "overview.foot_unique": { zh: "唯一原件", en: "Single source" },
  "overview.foot_agents": { zh: "{count} 个 Agent 接收", en: "Received by {count} Agents" },
  "overview.foot_market": { zh: "市场有可用版本", en: "Updates available" },
  "overview.foot_no_updates": { zh: "没有更新", en: "Up to date" },
  "overview.foot_limit": { zh: "上限 512 MB", en: "Limit 512 MB" },
  "overview.update_failed": { zh: "更新失败：{error}", en: "Update failed: {error}" },
  "overview.updated": { zh: "已更新 {name}", en: "Updated {name}" },
  "overview.scan_done": {
    zh: "已刷新 Agent 差异与本机探测结果",
    en: "Agent differences and local detection refreshed",
  },
  "overview.hero_title_a": { zh: "一份技能，", en: "One skill, " },
  "overview.hero_title_b": { zh: "所有 Agent 共用。", en: "shared by every Agent." },
  "overview.hero_sub": {
    zh: "技能库是唯一原件，Agent 目录只接收链接或复制件。改一处、处处生效，删错了还能从回收站拿回来。",
    en: "The vault holds the only original; Agent directories receive links or copies. Change it once and every Agent follows, and deleted skills can be restored from the trash.",
  },
  "overview.tip_distribute": {
    zh: "打开技能库，选择技能后分发",
    en: "Open the skill vault and distribute selected skills",
  },
  "overview.distribute": { zh: "分发技能", en: "Distribute skills" },
  "overview.tip_scan": { zh: "扫描本机所有 Agent 的技能目录", en: "Scan every Agent skill directory on this machine" },
  "overview.scan": { zh: "扫描本机", en: "Scan this machine" },
  "overview.tip_check_version": { zh: "手动检查软件版本更新", en: "Check for a new version of the app" },
  "overview.checking": { zh: "检查中…", en: "Checking…" },
  "overview.check_updates": { zh: "检查更新", en: "Check for updates" },
  "overview.tip_view_update": { zh: "查看新版本并更新", en: "View the new version and update" },
  "overview.new_version": { zh: "新版本 v{version}", en: "Version {version} available" },
  "overview.skeleton_stats": { zh: "正在统计技能库", en: "Counting the skill vault" },
  "overview.updatable_title": { zh: "可更新", en: "Updatable" },
  "overview.checking_market": { zh: "正在检查市场版本…", en: "Checking market versions…" },
  "overview.updatable_sub": {
    zh: "市场里有可用版本的已安装技能",
    en: "Installed skills with a newer version in the market",
  },
  "overview.tip_refresh_market": { zh: "重新检查市场源", en: "Check market sources again" },
  "overview.refresh": { zh: "刷新", en: "Refresh" },
  "overview.skeleton_rows": { zh: "正在载入可更新技能", en: "Loading updatable skills" },
  "overview.checking_market_dots": { zh: "正在检查市场更新…", en: "Checking for market updates…" },
  "overview.no_updates": { zh: "没有可更新的技能", en: "No updatable skills" },
  "overview.tip_update_skill": { zh: "更新 {name}", en: "Update {name}" },
  "overview.updating": { zh: "更新中…", en: "Updating…" },
  "overview.queued": { zh: "排队中", en: "Queued" },
  "overview.update": { zh: "更新", en: "Update" },
  "overview.release_notes": { zh: "版本说明", en: "Release notes" },
  "overview.release_notes_sub": { zh: "当前 v{version} 的更新内容", en: "What's new in v{version}" },
  "overview.this_version": { zh: "本版本", en: "This version" },
} as const satisfies Record<string, Message>;