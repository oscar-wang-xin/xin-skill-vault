import DOMPurify from "dompurify";
import { marked } from "marked";

marked.use({ gfm: true, breaks: true });

/** 把提示词正文渲染成安全的 HTML，供预览区使用。 */
export function renderMarkdown(source: string): string {
  const html = marked.parse(source || "", { async: false }) as string;
  return DOMPurify.sanitize(html);
}
