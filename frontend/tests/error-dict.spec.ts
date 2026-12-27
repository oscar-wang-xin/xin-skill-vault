import { afterEach, describe, expect, it } from "vitest";
import { locale } from "@/i18n";
import { translateErrorText } from "@/i18n/error-dict";
import { lastServiceError, captureServiceError } from "@/services/vault/shared";

const previous = locale.value;
afterEach(() => {
  locale.value = previous;
});

describe("Go 错误文案英文化（同源词典）", () => {
  it("常见错误模板与嵌套错误都能翻成英文，并保留占位符与路径", () => {
    expect(translateErrorText("技能库还没初始化")).toBe("vault is not initialized");
    expect(translateErrorText("E_IO: 扫描提示词目录失败: %w")).toBe("E_IO: failed to scan prompts directory: %w");
    expect(translateErrorText("E_NOT_FOUND: 提示词 %q 不存在")).toBe("E_NOT_FOUND: prompt %q does not exist");
    expect(translateErrorText("E_IO: 读取项目失败: open C:\\demo\\config.json: no such file"))
      .toBe("E_IO: failed to read project: open C:\\demo\\config.json: no such file");
  });

  it("纯英文消息原样返回", () => {
    expect(translateErrorText("plain English error")).toBe("plain English error");
  });

  it("英文界面下 captureServiceError 同时翻译 message 与 detail", () => {
    locale.value = "en";
    captureServiceError({ code: "E_IO", message: "E_IO: 写入提示词失败: %w", detail: "读取技能失败" });
    expect(lastServiceError.value?.message).toBe("E_IO: failed to write prompt: %w");
    expect(lastServiceError.value?.detail).toBe("failed to read skill");
  });

  it("中文界面下 captureServiceError 保留原文", () => {
    locale.value = "zh";
    captureServiceError({ code: "E_IO", message: "E_IO: 写入提示词失败: %w", detail: "读取技能失败" });
    expect(lastServiceError.value?.message).toBe("E_IO: 写入提示词失败: %w");
    expect(lastServiceError.value?.detail).toBe("读取技能失败");
  });
});
