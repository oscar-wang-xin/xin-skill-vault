/**
 * 清单里的 preview 字段可能是图片地址，也可能是内联 SVG 源码。
 *
 * 这里集中判断「能不能显示」：只有确实能渲染的内容才返回类型，
 * 空白、残缺标签、非图片地址一律返回空串——调用方据此决定
 * 是否显示预览入口，避免用户点开一块空白。
 */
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
