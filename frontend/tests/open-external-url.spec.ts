/**
 * 外部链接只放行 https（http 仅本机）：第三方数据不能驱动系统 URL 处理器。
 *
 * 返回值必须区分「被前端拦下」和「系统打不开」——三处调用方要给出不同文案。
 */
import { beforeEach, describe, expect, it, vi } from "vitest";

const OpenExternalURL = vi.fn(async () => undefined);

vi.mock("../bindings/xinskillvault/internal/vault/service.js", () => ({
  OpenExternalURL: (...args: unknown[]) => OpenExternalURL(...args),
}));

import { openExternalFailureText, openExternalWithToast } from "@/lib/external-link";
import { lastServiceError, openExternalURL } from "@/services/vault";

describe("openExternalURL", () => {
  beforeEach(() => {
    OpenExternalURL.mockClear();
    OpenExternalURL.mockImplementation(async () => undefined);
    lastServiceError.value = null;
  });

  it("forwards https links after trimming", async () => {
    await expect(openExternalURL("  https://github.com/xin-shu/xin-skill-vault  ")).resolves.toBe("ok");
    expect(OpenExternalURL).toHaveBeenCalledWith("https://github.com/xin-shu/xin-skill-vault");
  });

  it.each([
    "file:///C:/Windows/System32/calc.exe",
    "smb://host/share",
    "\\\\host\\share",
    "javascript:alert(1)",
    "ms-settings:privacy",
    "http://example.com/install.json",
    "",
  ])("refuses %s without touching the system handler", async (url) => {
    await expect(openExternalURL(url)).resolves.toBe("blocked");
    expect(OpenExternalURL).not.toHaveBeenCalled();
    expect(lastServiceError.value?.message).toContain("openExternalURL");
  });

  it("allows http on localhost for local manifests", async () => {
    await expect(openExternalURL("http://localhost:8080/feed.json")).resolves.toBe("ok");
    expect(OpenExternalURL).toHaveBeenCalledWith("http://localhost:8080/feed.json");
  });

  it("reports a system failure separately from a policy block", async () => {
    OpenExternalURL.mockImplementationOnce(async () => {
      throw new Error("no handler");
    });
    await expect(openExternalURL("https://example.com/a")).resolves.toBe("failed");
  });
});

describe("openExternalWithToast", () => {
  beforeEach(() => {
    OpenExternalURL.mockClear();
    OpenExternalURL.mockImplementation(async () => undefined);
  });

  it("stays silent when the system takes over", async () => {
    const toast = vi.fn();
    await expect(openExternalWithToast("https://example.com/a", toast)).resolves.toBe("ok");
    expect(toast).not.toHaveBeenCalled();
  });

  // 市场注册表里 homepage 写成 http:// 的条目很常见：以前点了毫无反应，
  // 现在必须说清是「只允许 https」，并且把被拦下的地址露出来。
  it("names the blocked url instead of blaming the system browser", async () => {
    const toast = vi.fn();
    const url = "http://example.com/install.json";
    await expect(openExternalWithToast(url, toast)).resolves.toBe("blocked");
    expect(toast).toHaveBeenCalledTimes(1);
    const [text, tone] = toast.mock.calls[0];
    expect(tone).toBe("warn");
    expect(text).toContain(url);
    expect(openExternalFailureText("blocked", url)).toBe(text);
    expect(text).not.toBe(openExternalFailureText("failed", url, "请检查系统浏览器"));
  });

  it("keeps the caller's own wording when the system fails", async () => {
    OpenExternalURL.mockImplementationOnce(async () => {
      throw new Error("no handler");
    });
    const toast = vi.fn();
    await expect(openExternalWithToast("https://example.com/a", toast, "请检查系统浏览器")).resolves.toBe("failed");
    expect(toast).toHaveBeenCalledWith("请检查系统浏览器", "warn");
  });
});
