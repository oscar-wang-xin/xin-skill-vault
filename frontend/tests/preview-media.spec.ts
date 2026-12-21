import { describe, expect, it } from "vitest";

import { hasPreview, previewKind, safePreviewHtml, sanitizePreviewSvg } from "@/lib/preview-media";

describe("preview media", () => {
  it("recognises inline svg", () => {
    expect(previewKind('<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>')).toBe("svg");
    expect(previewKind('  <svg viewBox="0 0 10 10"></svg>  ')).toBe("svg");
  });

  it("recognises image urls", () => {
    expect(previewKind("https://example.com/a.png")).toBe("url");
    expect(previewKind("http://example.com/a.png")).toBe("url");
    expect(previewKind("//cdn.example.com/a.png")).toBe("url");
    expect(previewKind("data:image/png;base64,AAAA")).toBe("url");
  });

  // 这些都不该被当成有预览图，否则卡片会多出一个点开是空白的入口。
  it("treats everything else as no preview", () => {
    for (const value of ["", "   ", null, undefined]) {
      expect(hasPreview(value)).toBe(false);
    }
    expect(previewKind("<!-- 注释 -->")).toBe("");
    expect(previewKind("<div>不是图形</div>")).toBe("");
    expect(previewKind("a.png")).toBe("");
    expect(previewKind("C:\\images\\a.png")).toBe("");
    expect(previewKind("example.com/a.png")).toBe("");
  });

  it("exposes a boolean helper", () => {
    expect(hasPreview('<svg viewBox="0 0 1 1"></svg>')).toBe(true);
    expect(hasPreview("https://example.com/a.png")).toBe(true);
    expect(hasPreview("")).toBe(false);
  });
});

/**
 * preview 字段来自远程清单（默认源 + 用户可配的 promptTipsUrl），Go 侧不做清洗，
 * 所以三处 v-html 之前都必须过消毒：只留图形，脚本 / 事件 / foreignObject 全剥掉。
 */
describe("preview svg sanitizer", () => {
  it("keeps the drawing itself intact", () => {
    const clean = sanitizePreviewSvg(
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M0 0h24v24H0z" fill="none"/><circle cx="8" cy="8" r="4"/></svg>',
    );
    expect(clean).toContain("<path");
    expect(clean).toContain("<circle");
    expect(safePreviewHtml('<svg viewBox="0 0 24 24"><rect width="8" height="8"/></svg>')).toContain("<rect");
  });

  it("strips script tags, event handlers and javascript: links", () => {
    const payloads = [
      '<svg onload="alert(1)"><rect width="10" height="10"/></svg>',
      '<svg><script>alert(1)</script><rect/></svg>',
      '<svg><foreignObject><img src="x" onerror="alert(1)"/></foreignObject><circle r="4"/></svg>',
      '<svg><a xlink:href="javascript:alert(1)"><text>点我</text></a><rect/></svg>',
      '<svg><rect onclick="alert(1)" width="4" height="4"/></svg>',
    ];
    for (const payload of payloads) {
      const clean = sanitizePreviewSvg(payload);
      expect(clean, payload).not.toMatch(/<script/i);
      expect(clean, payload).not.toMatch(/foreignObject/i);
      expect(clean, payload).not.toMatch(/\son\w+\s*=/i);
      expect(clean, payload).not.toMatch(/javascript:/i);
    }
  });

  it("treats an svg with nothing drawable left as no preview", () => {
    // 只有事件属性、没有任何图形的「预览」不该给用户留一个点开是空白的入口。
    expect(safePreviewHtml('<svg onload="alert(1)"></svg>')).toBe("");
    expect(safePreviewHtml('<svg><script>alert(1)</script></svg>')).toBe("");
  });

  it("only returns markup for inline svg, not for image urls", () => {
    expect(safePreviewHtml("https://example.com/a.png")).toBe("");
    expect(safePreviewHtml("<div>不是图形</div>")).toBe("");
    expect(safePreviewHtml("")).toBe("");
  });
});
