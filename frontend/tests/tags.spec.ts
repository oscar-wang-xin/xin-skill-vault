import { describe, expect, it } from "vitest";

import { applyTagColors, customTagColors, tagOf } from "@/lib/tags";

describe("tag colors", () => {
  it("uses backend custom colors over the sample palette", () => {
    applyTagColors({ design: "#123456" });
    expect(tagOf("design").color).toBe("#123456");
    expect(customTagColors.design).toBe("#123456");
    applyTagColors({});
    expect(tagOf("design").color).not.toBe("#123456");
  });
});
