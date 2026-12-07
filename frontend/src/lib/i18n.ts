import { ref } from "vue";

export type Locale = "zh" | "en";

const STORAGE_KEY = "xsv2-locale";

/** 当前界面语言；文案由 `@/i18n` 的 key-based 目录提供。 */
export const locale = ref<Locale>("zh");

export function setLocale(next: string): Locale {
  const normalized: Locale = next === "en" ? "en" : "zh";
  locale.value = normalized;
  document.documentElement.lang = normalized === "en" ? "en" : "zh-CN";
  try {
    localStorage.setItem(STORAGE_KEY, normalized);
  } catch {
    /* localStorage 不可用时只影响下次启动的预加载。 */
  }
  return normalized;
}

export function initLocale(): void {
  let stored = "zh";
  try {
    stored = localStorage.getItem(STORAGE_KEY) || "zh";
  } catch {
    /* 使用默认中文。 */
  }
  setLocale(stored);
}