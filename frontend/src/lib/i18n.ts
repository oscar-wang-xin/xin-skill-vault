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

/** 没有保存过语言时按系统语言判断：中文系统用中文，其余用英文。 */
function systemLocale(): Locale {
  const lang = (navigator.language || "").toLowerCase();
  return lang.startsWith("zh") ? "zh" : "en";
}

export function initLocale(): void {
  let stored = "";
  try {
    stored = localStorage.getItem(STORAGE_KEY) || "";
  } catch {
    /* localStorage 不可用时按系统语言判断。 */
  }
  // 不写回 storage：首次启动跟系统，用户主动选过之后才固定下来。
  const next: Locale = stored === "en" || stored === "zh" ? stored : systemLocale();
  locale.value = next;
  document.documentElement.lang = next === "en" ? "en" : "zh-CN";
}