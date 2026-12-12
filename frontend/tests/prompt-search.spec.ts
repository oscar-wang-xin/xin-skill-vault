import { describe, expect, it } from "vitest";

import { promptHit, promptMatches } from "../src/lib/prompt-search";

const prompt = {
  title: "周报模板",
  tags: ["办公", "weekly"],
  versions: [
    { version: 2, title: "周报模板 v2", body: "本周完成的事项：\n- 修复登录" },
    { version: 1, title: "初版", body: "旧的正文内容：季度复盘" },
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

describe("promptHit", () => {
  it("没有搜索词时返回 null", () => {
    expect(promptHit(prompt, "")).toBeNull();
  });

  it("标题命中优先", () => {
    const hit = promptHit(prompt, "周报");
    expect(hit?.where).toBe("title");
    expect(hit?.text).toBe("周报模板");
  });

  it("标签命中", () => {
    const hit = promptHit(prompt, "办公");
    expect(hit?.where).toBe("tag");
    expect(hit?.text).toBe("办公");
  });

  it("版本标题命中带版本号", () => {
    const hit = promptHit(prompt, "初版");
    expect(hit?.where).toBe("version");
    expect(hit?.version).toBe(1);
  });

  it("正文命中返回上下文片段并标注版本", () => {
    const hit = promptHit(prompt, "季度复盘");
    expect(hit?.where).toBe("body");
    expect(hit?.version).toBe(1);
    expect(hit?.text).toContain("季度复盘");
    // 片段应把换行压成空格，卡片上才是一行
    expect(hit?.text).not.toContain("\n");
  });

  it("长正文只截取命中附近", () => {
    const long = {
      title: "长文",
      tags: [],
      versions: [{ version: 1, body: "前置".repeat(80) + "关键词" + "后置".repeat(80) }],
    };
    const hit = promptHit(long, "关键词");
    expect(hit?.text).toContain("关键词");
    expect(hit?.clipped).toBe(true);
    expect(hit!.text.length).toBeLessThan(100);
  });

  it("不命中时返回 null", () => {
    expect(promptHit(prompt, "数据库迁移")).toBeNull();
  });
});
