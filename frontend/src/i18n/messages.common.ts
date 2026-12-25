/**
 * 共用弹窗与通用动作的 key-based 文案。
 */
import type { Message } from "./types";

export const commonMessages = {
  "dialog.confirm_title": { zh: "确认操作", en: "Confirm" },
  "dialog.ok": { zh: "确定", en: "OK" },
  "dialog.cancel": { zh: "取消", en: "Cancel" },
  "dialog.save": { zh: "保存", en: "Save" },
  "dialog.close": { zh: "关闭", en: "Close" },
  "dialog.content": { zh: "内容", en: "Content" },
  "dialog.content_required": { zh: "内容不能为空", en: "Content cannot be empty" },
  "dialog.danger_note": { zh: "此操作可能无法撤销", en: "This action may not be reversible" },
  "dialog.choose_action": { zh: "请选择处理方式", en: "Choose how to proceed" },
  "batch.processing": { zh: "处理中", en: "Processing" },
  "batch.do_not_close": {
    zh: "完成前请勿关闭窗口或重复操作",
    en: "Do not close the window or repeat the action until it finishes",
  },
  "update.kicker": { zh: "软件更新", en: "App update" },
  "update.found": { zh: "发现新版本 v{version}", en: "Version {version} is available" },
  "update.current_hint": {
    zh: "当前 v{current} · 点击查看更新内容",
    en: "Current v{current} · Click to view what's new",
  },
  "update.close": { zh: "关闭更新提示", en: "Dismiss the update notice" },
  "common.just_now": { zh: "刚刚", en: "Just now" },
  "common.minutes_ago": { zh: "{count} 分钟前", en: "{count} min ago" },
  "common.hours_ago": { zh: "{count} 小时前", en: "{count} h ago" },
  "common.days_ago": { zh: "{count} 天前", en: "{count} days ago" },
  "common.ungrouped": { zh: "未分组", en: "Ungrouped" },
  "common.preparing": { zh: "准备中…", en: "Preparing…" },
  "common.processing": { zh: "正在处理…", en: "Processing…" },
  "common.backend_call_failed": { zh: "后端调用失败", en: "Backend call failed" },
  "common.custom_directory": { zh: "自定义目录", en: "Custom directory" },
  "common.project_missing": { zh: "项目不存在", en: "Project not found" },
  "common.project_skills_save_failed": { zh: "保存项目技能关系失败", en: "Failed to save project skill relations" },
  "common.project_distribute_failed": { zh: "项目分发失败", en: "Project distribution failed" },
  "common.check_update_failed": { zh: "检查更新失败，请稍后重试", en: "Check for updates failed; try again later" },
  "common.update_failed_reason": { zh: "更新失败：{error}", en: "Update failed: {error}" },
  "common.update_failed_unknown_reason": { zh: "市场源不可用或安装包无法读取", en: "The market source is unavailable or the package cannot be read" },
  "common.download_update_failed": { zh: "下载更新失败，请稍后重试", en: "Downloading the update failed; try again later" },
  "common.start_installer_failed": { zh: "启动安装程序失败，请手动运行更新包", en: "Could not start the installer; run the update package manually" },
  "common.new_version_found": { zh: "发现新版本 {version}", en: "New version {version} found" },
  "common.up_to_date": { zh: "当前已经是最新版本", en: "You are on the latest version" },
  "common.link_blocked_https_only": {
    zh: "出于安全只允许打开 https 链接：{url}",
    en: "For safety, only https links can be opened: {url}",
  },
  "common.link_open_failed": { zh: "无法打开链接：{url}", en: "Cannot open the link: {url}" },
} as const satisfies Record<string, Message>;