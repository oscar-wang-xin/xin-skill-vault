import type { MessageKey } from "@/i18n";

/** 主题 id 到文案 key 的映射；主题数据本身保持 id/颜色不变。 */
export const THEME_KEYS: Record<string, MessageKey> = {
  "mech-gray": "settings.theme.mech_gray",
  "business-blue": "settings.theme.business_blue",
  mint: "settings.theme.mint",
  "alibaba-orange": "settings.theme.alibaba_orange",
  grape: "settings.theme.grape",
  "mech-amber": "settings.theme.mech_amber",
  "china-red": "settings.theme.china_red",
  "ink-black": "settings.theme.ink_black",
  "porcelain-blue": "settings.theme.porcelain_blue",
  night: "settings.theme.night",
};

export function themeKey(id: string): MessageKey {
  return THEME_KEYS[id] ?? "settings.theme.unknown";
}
