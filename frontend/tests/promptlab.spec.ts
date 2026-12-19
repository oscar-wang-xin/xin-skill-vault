/**
 * 提示词优化的前端工具函数。
 *
 * 两个容易出错的点钉死：
 * - 后端给的是 UTF-8 字节偏移，textarea 要的是 UTF-16 下标；
 * - 对比视图要把「删一行 + 增一行」合并成「修改」，而不是两条独立记录。
 */
import { describe, expect, it } from "vitest";

import { byteToCharIndex, promptDiff, promptDiffSummary, usableSpan } from "@/lib/promptlab";
import { handOffToPromptLab, hasPromptLabHandoff, takePromptLabHandoff } from "@/lib/promptlab-handoff";
import { promptLabSamples } from "@/lib/promptlab-samples";

describe("byteToCharIndex", () => {
  it("把中文字符的字节偏移换算成下标", () => {
    const text = "请把内容改写";
    // 「请」3 字节，「把」在字节 3、下标 1
    expect(byteToCharIndex(text, 0)).toBe(0);
    expect(byteToCharIndex(text, 3)).toBe(1);
    expect(byteToCharIndex(text, 6)).toBe(2);
    expect(byteToCharIndex(text, 18)).toBe(text.length);
  });

  it("混排时按字节累加", () => {
    const text = "ab中文cd";
    expect(byteToCharIndex(text, 2)).toBe(2); // ab 各 1 字节
    expect(byteToCharIndex(text, 5)).toBe(3); // ab + 中(3)
    expect(byteToCharIndex(text, 11)).toBe(6); // 全部
  });

  it("emoji 占 4 字节 2 个下标", () => {
    const text = "a😀b";
    expect(byteToCharIndex(text, 1)).toBe(1);
    expect(byteToCharIndex(text, 5)).toBe(3);
  });

  it("负数与越界都不会抛错", () => {
    expect(byteToCharIndex("中文", -1)).toBe(0);
    expect(byteToCharIndex("中文", 999)).toBe(2);
  });

  it("usableSpan 拒绝 -1 与越界", () => {
    expect(usableSpan(-1, -1, "中文")).toBe(false);
    expect(usableSpan(0, 6, "中文")).toBe(true);
    expect(usableSpan(0, 99, "中文")).toBe(false);
    expect(usableSpan(6, 3, "中文")).toBe(false);
  });
});

describe("promptDiff", () => {
  it("未改动的行标 same", () => {
    const rows = promptDiff("a\nb", "a\nb");
    expect(rows.map((r) => r.kind)).toEqual(["same", "same"]);
    expect(promptDiffSummary(rows)).toEqual({ added: 0, removed: 0, changed: 0 });
  });

  it("改动的一对合并成 modify", () => {
    const rows = promptDiff("第一行\n第二行", "第一行\n第二行改过");
    const kinds = rows.map((r) => r.kind);
    expect(kinds).toContain("modify");
    const modified = rows.find((r) => r.kind === "modify");
    expect(modified?.text).toBe("第二行");
    expect(modified?.next).toBe("第二行改过");
    expect(promptDiffSummary(rows)).toEqual({ added: 0, removed: 0, changed: 1 });
  });

  it("多出来的行算新增或删除", () => {
    const added = promptDiff("a", "a\nb\nc");
    expect(promptDiffSummary(added)).toEqual({ added: 2, removed: 0, changed: 0 });
    const removed = promptDiff("a\nb\nc", "a");
    expect(promptDiffSummary(removed)).toEqual({ added: 0, removed: 2, changed: 0 });
  });

  it("空文本不会炸", () => {
    expect(promptDiff("", "")).toEqual([]);
    expect(promptDiff("", "新增一行").map((r) => r.kind)).toEqual(["add"]);
  });
});

describe("promptlab handoff", () => {
  it("取一次就清空，刷新不会重复载入", () => {
    handOffToPromptLab({ promptId: "p1", title: "标题", body: "正文", category: "文案", tags: ["a"] });
    expect(hasPromptLabHandoff()).toBe(true);
    const first = takePromptLabHandoff();
    expect(first?.promptId).toBe("p1");
    expect(first?.tags).toEqual(["a"]);
    expect(hasPromptLabHandoff()).toBe(false);
    expect(takePromptLabHandoff()).toBeNull();
  });

  it("tags 是拷贝，外部数组改动不影响交接内容", () => {
    const tags = ["x"];
    handOffToPromptLab({ promptId: "", title: "", body: "正文", category: "", tags });
    tags.push("y");
    expect(takePromptLabHandoff()?.tags).toEqual(["x"]);
  });
});

describe("promptlab samples", () => {
  it("三份样本，差中好各一", () => {
    for (const locale of ["zh", "en"]) {
      const list = promptLabSamples(locale);
      expect(list.map((s) => s.id)).toEqual(["bad", "mid", "good"]);
      for (const sample of list) expect(sample.body.length).toBeGreaterThan(20);
    }
    expect(promptLabSamples("fr")[0].body).toContain("写");
  });
});
