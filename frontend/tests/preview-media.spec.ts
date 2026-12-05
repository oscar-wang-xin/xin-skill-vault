import { describe, expect, it } from "vitest";

import { hasPreview, previewKind } from "@/lib/preview-media";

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
