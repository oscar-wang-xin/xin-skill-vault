/**
 * 总览页分发流程演示的 key-based 文案。
 */
import type { Message } from "./types";

export const flowMessages = {
  "flow.link_name": { zh: "链接优先", en: "Prefer links" },
  "flow.link_desc": {
    zh: "在目标目录建 Junction 指向仓库，改一处、处处生效，不占额外空间。",
    en: "Create junctions in target directories pointing at the vault; one change applies everywhere without extra disk use.",
  },
  "flow.link_verb": { zh: "链接", en: "Link" },
  "flow.copy_name": { zh: "复制部署", en: "Copy deployment" },
  "flow.copy_desc": {
    zh: "目标目录拿到独立副本：适合离线交付、或 Agent 不支持链接的场景。",
    en: "Targets receive independent copies: for offline delivery or Agents that do not support links.",
  },
  "flow.copy_verb": { zh: "复制", en: "Copy" },
  "flow.auto_name": { zh: "智能匹配", en: "Auto" },
  "flow.auto_desc": {
    zh: "按目标能力自动选择：支持链接就链接，不支持才复制，失败自动降级。",
    en: "Pick per target: link when supported, copy otherwise, and fall back automatically on failure.",
  },
  "flow.auto_verb": { zh: "分发", en: "Distribute" },
  "flow.caption_idle": {
    zh: "流程预览：技能库是唯一原件，Agent 目录只接收链接或复制件。",
    en: "Preview: the vault holds the only original; Agent directories receive links or copies.",
  },
  "flow.caption_dispatch": {
    zh: "流程预览：把 {skill} 以「{mode}」方式交给 {target}",
    en: "Preview: hand {skill} to {target} using {mode}",
  },
  "flow.caption_received": {
    zh: "流程预览：{target} 收到 {skill}，随后校验内容指纹",
    en: "Preview: {target} received {skill}; verifying its content fingerprint",
  },
  "flow.caption_mode": { zh: "流程预览：{desc}", en: "Preview: {desc}" },
  "flow.symlink": { zh: "符号链接", en: "Symlink" },
  "flow.junction": { zh: "Junction", en: "Junction" },
  "flow.aria": { zh: "分发流程预览", en: "Distribution preview" },
  "flow.tabs_aria": { zh: "分发策略演示", en: "Distribution strategy demo" },
  "flow.local_vault": { zh: "本地仓库", en: "Local vault" },
  "flow.empty_hint": {
    zh: "在设置里启用并探测到 Agent 后，这里会显示真实的分发路径。",
    en: "Enable and detect Agents in Settings to see real distribution paths here.",
  },
} as const satisfies Record<string, Message>;