import { afterEach, describe, expect, it } from "vitest";

import { initLocale, locale, setLocale } from "@/lib/i18n";

describe("interface locale", () => {
  afterEach(() => {
    setLocale("zh");
    localStorage.clear();
    Object.defineProperty(navigator, "language", { value: "en-US", configurable: true });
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

  it("follows the system language when nothing is stored", () => {
    Object.defineProperty(navigator, "language", { value: "en-US", configurable: true });
    initLocale();
    expect(locale.value).toBe("en");
    // 跟系统走时不落盘，否则第一次启动就把结果锁死了。
    expect(localStorage.getItem("xsv2-locale")).toBeNull();

    Object.defineProperty(navigator, "language", { value: "zh-CN", configurable: true });
    initLocale();
    expect(locale.value).toBe("zh");
  });

  it("keeps a stored choice even when the system says otherwise", () => {
    Object.defineProperty(navigator, "language", { value: "zh-CN", configurable: true });
    localStorage.setItem("xsv2-locale", "en");
    initLocale();
    expect(locale.value).toBe("en");
  });
});