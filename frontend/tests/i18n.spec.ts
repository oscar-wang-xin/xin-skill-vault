import { afterEach, describe, expect, it } from "vitest";

import { setLocale, translateText } from "@/lib/i18n";

describe("interface locale", () => {
  afterEach(() => {
    setLocale("zh");
    document.body.innerHTML = "";
  });

  it("translates static text and tooltip attributes, then restores them", () => {
    document.body.innerHTML = `
      <nav><span>技能库</span><button data-tip="设置" title="设置">设置</button></nav>
      <p>已选 3 个技能</p>
    `;

    setLocale("en");

    expect(document.querySelector("nav span")?.textContent).toBe("Skill Vault");
    expect(document.querySelector("nav button")?.getAttribute("data-tip")).toBe("Settings");
    expect(document.querySelector("nav button")?.getAttribute("title")).toBe("Settings");
    expect(document.querySelector("p")?.textContent).toBe("Selected 3 skills");

    setLocale("zh");

    expect(document.querySelector("nav span")?.textContent).toBe("技能库");
    expect(document.querySelector("nav button")?.getAttribute("data-tip")).toBe("设置");
    expect(document.querySelector("p")?.textContent).toBe("已选 3 个技能");
  });

  // 清单页的计数单位写在模板里，靠片段规则翻译；写错会让英文界面残留中文量词。
  it("translates feed counts with their units", () => {
    setLocale("en");
    expect(translateText("193 个技能")).toBe("193 skills");
    expect(translateText("12 / 193 个技能")).toBe("12 / 193 skills");
    expect(translateText("19 条技巧")).toBe("19 tips");
    expect(translateText("5 / 19 条技巧")).toBe("5 / 19 tips");
  });

  it("translates settings navigation and theme tooltips", () => {
    setLocale("en");

    expect(translateText("总览（G O）")).toBe("Overview (G O)");
    expect(translateText("外观")).toBe("Appearance");
    expect(translateText("切换到「机甲冷灰」主题")).toBe('Switch to "Graphite" theme');
  });

  it("translates recent log and batch-operation labels", () => {
    setLocale("en");

    expect(translateText("日志保留")).toBe("Log retention");
    expect(translateText("正在删除 archive")).toBe("Deleting archive");
    expect(translateText("已清除 3 个日志")).toBe("Cleared 3 logs");
    expect(translateText("2 个项目 · 每个项目单独挑选技能，并指定它给哪些 Agent 使用")).toBe(
      "2 projects · Each project individually selects skills and specifies which Agents it uses",
    );
  });
});
