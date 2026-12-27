/**
 * 会话模块（会话 / 清理 两个 tab）的 key-based 文案。
 */
import type { Message } from "./types";

export const sessionsMessages = {
  "sessions.copy_resume": { zh: "复制继续命令", en: "Copy resume command" },
  "sessions.resume_copied": { zh: "已复制：{cmd}", en: "Copied: {cmd}" },
  "sessions.copy_failed": { zh: "复制失败，请手动选择", en: "Copy failed, select it manually" },
  "sessions.tab_sessions": { zh: "会话", en: "Sessions" },
  "sessions.tab_cleanup": { zh: "清理", en: "Cleanup" },
  "sessions.tabs_aria": { zh: "会话模块分区", en: "Sessions sections" },

  // 会话 tab
  "sessions.page_summary": { zh: "{count} 个会话 · {size}", en: "{count} sessions · {size}" },
  "sessions.search_placeholder": { zh: "搜索全部会话", en: "Search all sessions" },
  "sessions.search_tip": { zh: "搜索会话原文，不做格式解析", en: "Searches the raw transcripts" },
  "sessions.searching": { zh: "搜索中…", en: "Searching…" },
  "sessions.refresh": { zh: "重新扫描", en: "Rescan" },
  "sessions.scanning": { zh: "扫描中…", en: "Scanning…" },
  "sessions.untitled": { zh: "（未命名会话）", en: "(untitled session)" },
  "sessions.open_dir": { zh: "目录", en: "Folder" },
  "sessions.delete": { zh: "删除", en: "Delete" },
  "sessions.select_all": { zh: "全选", en: "Select all" },
  "sessions.delete_confirm": {
    zh: "把选中的 {count} 个会话移到系统回收站？",
    en: "Move {count} selected sessions to the system trash?",
  },
  "sessions.deleted": { zh: "已移到系统回收站", en: "Moved to the system trash" },
  "sessions.delete_total": { zh: "合计 {size}", en: "Total {size}" },
  "sessions.more_items": { zh: "另有 {count} 个", en: "{count} more" },
  "sessions.delete_failed": { zh: "{count} 个未能移动", en: "{count} could not be moved" },
  "sessions.missing_sources": {
    zh: "本机未检测到：{list}",
    en: "Not found on this machine: {list}",
  },
  "sessions.search_hits": { zh: "找到 {count} 处「{query}」", en: "{count} hits for \"{query}\"" },
  "sessions.search_meta": {
    zh: "扫描 {files} 个文件（{size}），用时 {ms} 毫秒",
    en: "Scanned {files} files ({size}) in {ms} ms",
  },
  "sessions.search_empty": { zh: "未找到匹配的内容", en: "No matching text" },
  "sessions.backend_unavailable": { zh: "后端服务不可用", en: "Backend service unavailable" },
  "sessions.load_failed": { zh: "读取会话失败：{error}", en: "Could not read sessions: {error}" },
  "sessions.search_failed": { zh: "搜索失败：{error}", en: "Search failed: {error}" },
  "sessions.delete_request_failed": {
    zh: "删除会话失败：{error}",
    en: "Could not move the sessions: {error}",
  },
  "sessions.cleanup_scan_failed": {
    zh: "扫描可清理项失败：{error}",
    en: "Could not scan for cleanable items: {error}",
  },
  "sessions.cleanup_run_failed": {
    zh: "清理失败：{error}",
    en: "Could not clean the selected items: {error}",
  },
  "sessions.search_clear": { zh: "清空", en: "Clear" },
  "sessions.search_truncated": { zh: "结果已截断", en: "Results truncated" },
  "sessions.empty": { zh: "未检测到会话", en: "No sessions found" },
  "sessions.empty_hint": {
    zh: "自动读取本机已安装 AI 工具的对话记录；未检测到的来源会列在左栏下方",
    en: "Reads local chat histories from installed AI tools; sources not found on this machine appear below the list",
  },
  "sessions.category_version": { zh: "版本文件", en: "Version files" },
  "sessions.category_cache": { zh: "缓存", en: "Cache" },
  "sessions.category_log": { zh: "日志", en: "Logs" },
  "sessions.category_temp": { zh: "临时文件", en: "Temporary files" },

  // 清理 tab
  "sessions.cleanup_summary": { zh: "可回收 {size} · {count} 项", en: "{size} reclaimable · {count} items" },
  "sessions.cleanup_empty": { zh: "暂无可清理的内容", en: "Nothing to clean" },
  "sessions.keep": { zh: "保留", en: "Kept" },
  "sessions.clean_now": { zh: "清理", en: "Clean" },
  "sessions.clean_confirm": {
    zh: "把选中的 {count} 项移到系统回收站？",
    en: "Move {count} selected items to the system trash?",
  },
  "sessions.clean_done": {
    zh: "已移到系统回收站，可在回收站恢复",
    en: "Moved to the system trash; restorable from there",
  },
  "sessions.clean_total": { zh: "合计释放 {size}", en: "Frees {size} in total" },
  "sessions.not_included": { zh: "不建议删除", en: "Not recommended for deletion" },
  "sessions.not_included_hint": {
    zh: "会话记录、数据库与应用私有存储删除后会造成历史丢失或数据损坏，本模块不提供清理。",
    en: "Session histories, databases and application storage would lose history or corrupt data if deleted, so this module does not clean them.",
  },
  "sessions.items_count": { zh: "{count} 个文件", en: "{count} files" },
  "sessions.blocked_hint": { zh: "{name} 正在运行，请先关闭", en: "{name} is running; close it first" },
  "sessions.size_unknown": { zh: "—", en: "—" },

  // 表头
  "sessions.col_title": { zh: "会话", en: "Session" },
  "sessions.col_project": { zh: "项目", en: "Project" },
  "sessions.col_size": { zh: "大小", en: "Size" },
  "sessions.col_updated": { zh: "最后活动", en: "Last active" },
  "sessions.col_objects": { zh: "可删除", en: "Deletable" },
  "sessions.no_file": { zh: "无独立文件", en: "No file" },
  "sessions.unsupported_head": { zh: "暂不支持的来源", en: "Unsupported sources" },
  "sessions.partial_head": { zh: "覆盖不完整的来源", en: "Incomplete sources" },
  "sessions.no_file_tip": {
    zh: "这类会话保存在应用自己的数据库中，没有独立文件可供打开或搜索",
    en: "This tool keeps chats in its own database; no file exists to open or search",
  },
  "sessions.col_reclaim": { zh: "可回收", en: "Reclaimable" },
  "sessions.col_reason": { zh: "说明", en: "Why" },
} satisfies Record<string, Message>;
