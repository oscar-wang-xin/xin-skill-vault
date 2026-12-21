import DOMPurify from "dompurify";
import { marked } from "marked";

marked.use({ gfm: true, breaks: true });

/**
 * 渲染出来的锚点统一补 `rel`、去掉 `target`。
 *
 * - `rel="noreferrer noopener"`：远程正文里的链接不该把来源信息带出去。
 * - 去掉 `target`：桌面壳没处理 `NewWindowRequested`（Wails v3.1.0），
 *   `target="_blank"` 会弹出一个不受控的 webview 窗口；外链一律交给
 *   `lib/markdown-links.ts` 的点击守卫转给系统浏览器。
 *
 * 用 hook 而不是渲染后再改 DOM：hook 只在一处生效，所有调用方自动带上。
 */
DOMPurify.addHook("afterSanitizeAttributes", (node) => {
  if ((node.tagName || "").toUpperCase() !== "A") return;
  node.setAttribute("rel", "noreferrer noopener");
  node.removeAttribute("target");
});

/** 把提示词正文渲染成安全的 HTML，供预览区使用。 */
export function renderMarkdown(source: string): string {
  const html = marked.parse(source || "", { async: false }) as string;
  return DOMPurify.sanitize(html);
}
