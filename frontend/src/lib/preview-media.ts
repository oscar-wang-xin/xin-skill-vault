/**
 * 清单里的 preview 字段可能是图片地址，也可能是内联 SVG 源码。
 *
 * 这里集中判断「能不能显示」：只有确实能渲染的内容才返回类型，
 * 空白、残缺标签、非图片地址一律返回空串——调用方据此决定
 * 是否显示预览入口，避免用户点开一块空白。
 *
 * 内联 SVG 是**远程数据**（技巧清单来自远端 JSON，用户还能在设置里改 feed 地址，
 * 后端 ParsePromptTips 不做内容清洗），所以任何走 v-html 的地方都必须先过
 * sanitizePreviewSvg：只保留图形，脚本/事件/foreignObject 一律剥掉。
 */
import DOMPurify from "dompurify";

export type PreviewKind = "svg" | "url" | "";

export function previewKind(raw?: string | null): PreviewKind {
  const value = (raw || "").trim();
  if (!value) return "";
  if (value.startsWith("<")) {
    // 内联图形：必须含 <svg，注释或残标签不算
    return /<svg[\s>]/i.test(value) ? "svg" : "";
  }
  // 图片地址：带协议头，或 data:image，或以 // 开头的协议相对地址
  return /^(https?:\/\/|data:image\/|\/\/)/i.test(value) ? "url" : "";
}

export const hasPreview = (raw?: string | null): boolean => previewKind(raw) !== "";

/**
 * 内联 SVG 的消毒配置。
 *
 * USE_PROFILES 只开 svg（+ 滤镜），HTML 标签（`<img onerror>` 之类）整体不在白名单里；
 * FORBID_TAGS / FORBID_ATTR 是第二道闸，防止将来有人放开 profile 时把
 * `<script>`、`<foreignObject>`（可以嵌 HTML）与 `on*` 事件属性一起放进来。
 */
const SVG_SANITIZE_CONFIG = {
  USE_PROFILES: { svg: true, svgFilters: true },
  FORBID_TAGS: ["script", "foreignObject"],
  FORBID_ATTR: ["onload", "onerror", "onclick", "onmouseover", "onfocus"],
};

/** 消毒后的内联 SVG；不是 SVG 时返回空串。 */
export function sanitizePreviewSvg(raw?: string | null): string {
  const value = (raw || "").trim();
  if (!value || previewKind(value) !== "svg") return "";
  return DOMPurify.sanitize(value, SVG_SANITIZE_CONFIG);
}

/** 消毒后还剩图形元素：整段只是 `<svg onload=...>` 时不算有预览图。 */
const DRAWABLE_SVG = /<(?:path|rect|circle|ellipse|line|polyline|polygon|text|tspan|image|use|g|symbol|pattern|defs|clipPath|mask|linearGradient|radialGradient|filter)\b/i;

/**
 * 供 `v-html` 使用：只返回消毒过的 SVG，其余情况返回空串。
 *
 * 三处预览（明细缩略图、明细放大、预览弹窗）都走这里，
 * 调用方拿到空串就别渲染预览位。
 */
export function safePreviewHtml(raw?: string | null): string {
  const clean = sanitizePreviewSvg(raw);
  return clean && DRAWABLE_SVG.test(clean) ? clean : "";
}
