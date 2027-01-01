import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

import { promptAssetURL } from "@/services/vault";
import { formatAssetSize, MAX_PROMPT_ASSET_SIZE, MAX_PROMPT_ASSETS } from "@/views/prompts/usePromptAssets";

describe("prompt assets", () => {
  it("formats sizes", () => {
    expect(formatAssetSize(512)).toBe("512 B");
    expect(formatAssetSize(2048)).toBe("2 KB");
    expect(formatAssetSize(50 * 1024 * 1024)).toBe("50.0 MB");
  });

  it("builds asset and thumbnail urls", () => {
    expect(promptAssetURL("pa_1")).toBe("/__prompt-assets/pa_1");
    expect(promptAssetURL("pa_1", true)).toBe("/__prompt-assets/pa_1?thumb=1");
    expect(promptAssetURL("a/b")).toBe("/__prompt-assets/a%2Fb");
  });

  // 前端的数量 / 大小上限要和后端常量保持一致（改了一边忘了另一边会被这条拦下）。
  it("matches backend limits", () => {
    const goFile = path.resolve(process.cwd(), "../internal/vault/prompt_assets.go");
    const src = fs.readFileSync(goFile, "utf8");
    expect(src).toContain(`maxPromptAssetSize = ${MAX_PROMPT_ASSET_SIZE / (1 << 20)} << 20`);
    expect(src).toContain(`maxPromptAssetsPerPrompt = ${MAX_PROMPT_ASSETS}`);
  });
});
