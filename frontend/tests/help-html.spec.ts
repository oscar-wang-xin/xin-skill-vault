import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

import { APP_META } from "../src/lib/app-meta";
import { HELP_MARKDOWN, helpVersion } from "../src/lib/help-doc";

// vitest 的 import.meta.url 是 http 协议，取不到磁盘路径；cwd 是 frontend/。
const htmlPath = path.resolve(process.cwd(), "../docs/help.html");
const html = fs.readFileSync(htmlPath, "utf8");

/** 从 Markdown 里取二级标题，排除「目录」这一节。 */
function markdownSections(markdown: string): string[] {
  return [...markdown.matchAll(/^##\s+(.+)$/gm)]
    .map((match) => match[1].trim())
    .filter((text) => text !== "目录");
}

describe("docs/help.html", () => {
  it("是独立可打开的页面", () => {
    expect(html.startsWith("<!DOCTYPE html>")).toBe(true);
    expect(html).toContain("<title>");
    expect(html).toContain('lang="zh-CN"');
  });

  it("不依赖外部资源（可离线 / 可直接上传）", () => {
    expect(html).not.toMatch(/<link[^>]+href="https?:/i);
    expect(html).not.toMatch(/<script[^>]+src=/i);
    expect(html).not.toMatch(/@import\s+url\(/i);
  });

  it("版本与当前程序一致", () => {
    expect(html).toContain(`v${APP_META.version}`);
    expect(helpVersion()).toBe(APP_META.version);
  });

  it("目录覆盖 Markdown 的全部章节", () => {
    for (const heading of markdownSections(HELP_MARKDOWN)) {
      // 标题在正文里渲染过（可能带内联标签），只校验纯文本部分
      const plain = heading.replace(/\*\*/g, "");
      expect(html).toContain(plain);
    }
  });

  it("带了每节锚点", () => {
    const anchors = [...html.matchAll(/<h2 id="(sec-\d+)">/g)].map((m) => m[1]);
    expect(anchors.length).toBe(markdownSections(HELP_MARKDOWN).length);
    expect(anchors[0]).toBe("sec-1");
  });

  it("有打印与深色样式", () => {
    expect(html).toContain("@media print");
    expect(html).toContain("prefers-color-scheme: dark");
  });
});
