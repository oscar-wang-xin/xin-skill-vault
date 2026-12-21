/**
 * 渲染远程 Markdown 的容器共用的链接点击守卫。
 *
 * 技巧清单、更新说明这些正文来自远端（用户还能在设置里改 feed 地址），
 * `renderMarkdown` 会把 `[x](https://…)` 渲染成 `<a href>`，过完 DOMPurify 锚点照样保留。
 * 桌面壳里点一下，整个 webview 就导航到外部站点——应用界面被替换掉、回不来
 * （`webview_window_windows.go` 在 navigationCompleted 里无条件 ExecJS）。
 *
 * 所以每个 `v-html` 渲染 Markdown 的容器都要挂这个守卫：
 * - `http(s)://…` → 交给系统浏览器（被协议校验拦下时 toast 里给出地址，用户可复制）
 * - `#锚点` → 在给定容器里滚动
 * - 其它（相对路径、`javascript:` 之类）→ 直接吞掉，既不导航也不冒泡
 */
import { openExternalWithToast, type ExternalLinkToaster } from "@/lib/external-link";

/** 只有带 http(s) 协议的链接交给系统浏览器；其余一律不当外链处理。 */
const EXTERNAL_LINK = /^https?:\/\//i;

export interface MarkdownLinkOptions {
  /** 打不开 / 被拦下时的提示通道。 */
  toast: ExternalLinkToaster;
  /** `#锚点` 的查找与滚动范围；不给就只吞掉、不滚动。 */
  scope?: () => HTMLElement | null | undefined;
}

/**
 * 处理一次点击：命中锚点时拦下默认导航，按协议分流。
 *
 * 返回「这次点击是否落在链接上」，调用方与测试据此判断是否已处理。
 */
export function onMarkdownLinkClick(event: MouseEvent, options: MarkdownLinkOptions): boolean {
  const anchor = (event.target as Element | null)?.closest?.("a");
  if (!anchor) return false;
  const href = anchor.getAttribute("href") || "";
  // 拦下默认导航：不拦的话 webview 会直接跳走（应用界面回不来）。
  event.preventDefault();
  // 容器本身可能也监听 click（例如技巧卡片点开明细），链接不该顺带触发它。
  event.stopPropagation();
  if (EXTERNAL_LINK.test(href)) {
    void openExternalWithToast(href, options.toast);
    return true;
  }
  if (href.startsWith("#")) {
    const scope = options.scope?.();
    try {
      scope?.querySelector(href)?.scrollIntoView({ block: "start", behavior: "smooth" });
    } catch {
      /* 远程内容里的锚点可能不是合法选择器（`#a b` 之类），忽略即可。 */
    }
  }
  return true;
}
