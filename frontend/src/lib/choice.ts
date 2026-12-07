import { ref } from "vue";

import { t } from "@/i18n";

/**
 * 三选一弹窗：用于「覆盖 / 并存 / 取消」这类无法用布尔回答的确认。
 *
 * 与 confirmAction 一样是全局单例：同一时刻只显示一个，
 * 新的请求会取消未决的上一个。
 */
export interface ChoiceOption {
  /** 选项标识，作为 Promise 的结果返回 */
  value: string;
  label: string;
  /** 次要说明，显示在按钮下方的解释文字 */
  hint?: string;
  /** danger 会标红，用于有破坏性的选项 */
  tone?: "primary" | "danger";
}

export interface ChoiceState {
  title: string;
  message: string;
  options: ChoiceOption[];
  cancelText: string;
}

export const choiceState = ref<ChoiceState | null>(null);

let resolveCurrent: ((value: string | null) => void) | null = null;

/** 弹出三选一；用户取消或关闭时返回 null。 */
export function choiceAction(
  message: string,
  options: ChoiceOption[],
  extra: Partial<Omit<ChoiceState, "message" | "options">> = {},
): Promise<string | null> {
  if (resolveCurrent) {
    const previous = resolveCurrent;
    resolveCurrent = null;
    previous(null);
  }
  return new Promise<string | null>((resolve) => {
    resolveCurrent = resolve;
    choiceState.value = {
      title: extra.title ?? t("dialog.choose_action"),
      message,
      options,
      cancelText: extra.cancelText ?? t("dialog.cancel"),
    };
  });
}

export function resolveChoice(value: string | null) {
  const resolve = resolveCurrent;
  resolveCurrent = null;
  choiceState.value = null;
  resolve?.(value);
}
