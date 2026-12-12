import { describe, expect, it, vi } from "vitest";

import { usePromptCopy } from "../src/composables/usePromptCopy";

describe("usePromptCopy", () => {
  it("没有变量时直接复制原文", async () => {
    const copy = vi.fn().mockResolvedValue(true);
    const fill = vi.fn();
    const { copyBody } = usePromptCopy({ copy, fill });

    await expect(copyBody("普通正文")).resolves.toBe("copied");
    expect(copy).toHaveBeenCalledWith("普通正文");
    expect(fill).not.toHaveBeenCalled();
  });

  it("有变量时先弹窗，再复制填好的内容", async () => {
    const copy = vi.fn().mockResolvedValue(true);
    const fill = vi.fn().mockResolvedValue({ 主题: "半导体", 读者: "采购" });
    const { copyBody } = usePromptCopy({ copy, fill });

    await expect(copyBody("给{{读者}}讲{{主题}}")).resolves.toBe("copied");
    expect(fill).toHaveBeenCalledTimes(1);
    expect(fill.mock.calls[0][1]).toEqual(["读者", "主题"]);
    expect(copy).toHaveBeenCalledWith("给采购讲半导体");
  });

  it("取消填值时不复制，返回 canceled", async () => {
    const copy = vi.fn();
    const fill = vi.fn().mockResolvedValue(null);
    const { copyBody } = usePromptCopy({ copy, fill });

    await expect(copyBody("{{a}}")).resolves.toBe("canceled");
    expect(copy).not.toHaveBeenCalled();
  });

  it("留空的变量保留占位符", async () => {
    const copy = vi.fn().mockResolvedValue(true);
    const fill = vi.fn().mockResolvedValue({ a: "1", b: "  " });
    const { copyBody } = usePromptCopy({ copy, fill });

    await copyBody("{{a}}-{{b}}");
    expect(copy).toHaveBeenCalledWith("1-{{b}}");
  });

  it("复制失败返回 failed", async () => {
    const copy = vi.fn().mockResolvedValue(false);
    const { copyBody } = usePromptCopy({ copy, fill: vi.fn() });

    await expect(copyBody("正文")).resolves.toBe("failed");
  });
});
