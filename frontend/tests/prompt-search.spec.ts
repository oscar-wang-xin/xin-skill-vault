import { describe, expect, it } from "vitest";

import { promptMatches } from "../src/lib/prompt-search";

const prompt = {
  title: "周报模板",
  tags: ["办公", "weekly"],
  versions: [
    { title: "周报模板 v2", body: "本周完成的事项：\n- 修复登录" },
    { title: "初版", body: "旧的正文内容：季度复盘" },
  ],
};

describe("promptMatches", () => {
  it("空查询一律匹配", () => {
    expect(promptMatches(prompt, "")).toBe(true);
    expect(promptMatches(prompt, "   ")).toBe(true);
  });

  it("命中标题与标签", () => {
    expect(promptMatches(prompt, "周报")).toBe(true);
    expect(promptMatches(prompt, "office")).toBe(false);
    expect(promptMatches(prompt, "办公")).toBe(true);
    expect(promptMatches(prompt, "weekly")).toBe(true);
  });

  it("命中展示版本的正文", () => {
    expect(promptMatches(prompt, "修复登录")).toBe(true);
  });

  it("命中非展示版本的正文", () => {
    // 第二版内容不在 versions[0] 里，也必须能搜到。
    expect(promptMatches(prompt, "季度复盘")).toBe(true);
  });

  it("命中非展示版本的标题", () => {
    expect(promptMatches(prompt, "初版")).toBe(true);
  });

  it("大小写不敏感", () => {
    expect(promptMatches(prompt, "WEEKLY")).toBe(true);
    expect(promptMatches({ ...prompt, title: "Weekly Report" }, "weekly")).toBe(true);
  });

  it("完全不相关时不匹配", () => {
    expect(promptMatches(prompt, "数据库迁移")).toBe(false);
  });
});
