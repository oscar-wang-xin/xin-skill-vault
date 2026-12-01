import { describe, expect, it } from "vitest";

import router from "@/router";

describe("router", () => {
  it("七条业务路由都能解析到有名字的页面", () => {
    const expected = ["/overview", "/library", "/market", "/agent", "/projects", "/prompts", "/settings"];
    for (const path of expected) {
      expect(router.resolve(path).name, path).toBeTruthy();
    }
  });

  it("根路径重定向到总览", async () => {
    await router.push("/");
    expect(router.currentRoute.value.path).toBe("/overview");
  });

  it("未知路径落到兜底页，而不是白屏", async () => {
    await router.push("/nope/whatever");
    expect(router.currentRoute.value.name).toBe("not-found");
  });
});
