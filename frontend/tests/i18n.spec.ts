import { afterEach, describe, expect, it } from "vitest";

import { setLocale } from "@/lib/i18n";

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
});
