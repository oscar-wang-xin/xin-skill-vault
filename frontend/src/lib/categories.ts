/**
 * 分类页签的共享约定。
 *
 * 页签组件与使用它的页面必须对「全部」和「未分类」用同一个标识，
 * 否则选中态对不上。集中在这里定义，避免各页面各写一份字符串。
 */

/** 「全部」页签的标识。用不可见字符开头，与任何真实分类名都不会冲突。 */
export const ALL_TAB = "\u0000all";

/** 没有分类的记录归到这一组，排在最后。 */
export const UNCATEGORIZED = "未分类";

/** 把记录上的原始分类名归一成页签用的名字。 */
export function normalizeCategory(raw?: string | null): string {
  return (raw || "").trim() || UNCATEGORIZED;
}
