/**
 * index.html 里 CSP meta 的守卫：别在改页面时被顺手删掉或放宽。
 */
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

// vitest 的 cwd 取决于从哪跑的（frontend/ 或仓库根），两处都试一下。
const candidate = ["index.html", "frontend/index.html"]
  .map((p) => resolve(process.cwd(), p))
  .find((p) => existsSync(p));
const html = readFileSync(candidate ?? "index.html", "utf-8");
const meta = html.match(/http-equiv="Content-Security-Policy"[\s\S]*?content="([^"]+)"/);
const csp = meta?.[1] ?? "";

describe("index.html Content-Security-Policy", () => {
  it("ships a CSP meta", () => {
    expect(csp).toContain("default-src 'self'");
    expect(csp).toContain("connect-src 'self'");
  });

  it("blocks inline scripts and plugins", () => {
    expect(csp).toContain("script-src 'self'");
    expect(csp).not.toMatch(/script-src[^;]*unsafe-inline/);
    expect(csp).toContain("object-src 'none'");
    expect(csp).toContain("base-uri 'self'");
  });

  it("allows the image sources previewKind accepts (https, http, data)", () => {
    const img = (csp.match(/img-src[^;]*/) || [""])[0];
    expect(img).toContain("https:");
    expect(img).toContain("http:");
    expect(img).toContain("data:");
  });
});
