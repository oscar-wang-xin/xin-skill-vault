import { ref } from "vue";

import { t } from "@/i18n";

export interface PromptOptions {
  title: string;
  message?: string;
  label?: string;
  placeholder?: string;
  value?: string;
  confirmText?: string;
  cancelText?: string;
  maxLength?: number;
}

export interface PromptState extends PromptOptions {
  confirmText: string;
  cancelText: string;
}

/** 全局输入弹窗状态；由 App 根层的 PromptDialog 消费。 */
export const promptState = ref<PromptState | null>(null);

let resolveCurrent: ((value: string | null) => void) | null = null;

/** 替代 window.prompt；取消或关闭返回 null。 */
export function promptAction(options: PromptOptions): Promise<string | null> {
  if (resolveCurrent) {
    const previous = resolveCurrent;
    resolveCurrent = null;
    previous(null);
  }
  return new Promise<string | null>((resolve) => {
    resolveCurrent = resolve;
    promptState.value = {
      ...options,
      confirmText: options.confirmText ?? t("dialog.save"),
      cancelText: options.cancelText ?? t("dialog.cancel"),
    };
  });
}

export function resolvePrompt(value: string | null): void {
  const resolve = resolveCurrent;
  resolveCurrent = null;
  promptState.value = null;
  resolve?.(value);
}
