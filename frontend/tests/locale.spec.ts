import { afterEach, describe, expect, it } from "vitest";

import { initLocale, locale, setLocale } from "@/lib/i18n";

describe("interface locale", () => {
  afterEach(() => {
    setLocale("zh");
    localStorage.clear();
  });

  it("only accepts zh or en", () => {
    expect(setLocale("en")).toBe("en");
    expect(setLocale("fr")).toBe("zh");
    expect(setLocale("zh-CN")).toBe("zh");
  });

  it("persists the choice and updates the document language", () => {
    setLocale("en");
    expect(localStorage.getItem("xsv2-locale")).toBe("en");
    expect(document.documentElement.lang).toBe("en");

    setLocale("zh");
    expect(localStorage.getItem("xsv2-locale")).toBe("zh");
    expect(document.documentElement.lang).toBe("zh-CN");
  });

  it("restores the stored locale on startup", () => {
    localStorage.setItem("xsv2-locale", "en");
    initLocale();
    expect(locale.value).toBe("en");
  });
});