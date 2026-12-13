import { describe, expect, it } from "vitest";

import { APP_META } from "../src/lib/app-meta";
import { HELP_MARKDOWN, helpTitle, helpVersion } from "../src/lib/help-doc";

describe("使用帮助文档", () => {
  it("有一级标题", () => {
    expect(helpTitle()).toContain("使用帮助");
  });

  it("标注了适用版本，且与当前程序版本一致", () => {
    // 发版时忘了更新 docs/help.md 会在这里挂掉——
    // 「每次迭代都要更新帮助文件」靠这条兜底，而不是靠记性。
    expect(helpVersion()).toBe(APP_META.version);
  });

  it("覆盖主要章节", () => {
    const required = [
      "## 1. 这是什么",
      "## 2. 安装与启动",
      "## 3. 界面与快捷键",
      "## 4. 技能库",
      "## 5. 市场",
      "## 6. Agent 与分发",
      "## 7. 提示词",
      "## 9. 会话与清理",
      "## 10. 回收站",
      "## 11. 设置",
      "## 12. 数据、备份与迁移",
      "## 13. 常见问题",
    ];
    for (const heading of required) {
      expect(HELP_MARKDOWN).toContain(heading);
    }
  });

  it("写了便携模式的启用方式", () => {
    expect(HELP_MARKDOWN).toContain("portable.txt");
  });

  it("列出全部导航快捷键", () => {
    for (const key of ["`G` 然后 `O`", "`G` 然后 `L`", "`G` 然后 `D`", "`G` 然后 `S`", "`Ctrl/Cmd + K`"]) {
      expect(HELP_MARKDOWN).toContain(key);
    }
  });

  it("没有未替换的占位符", () => {
    expect(HELP_MARKDOWN).not.toMatch(/\{\{[a-z_]+\}\}/i);
    expect(HELP_MARKDOWN).not.toContain("TODO");
    expect(HELP_MARKDOWN).not.toContain("TBD");
  });
});
