import { ref } from "vue";

import { t } from "@/i18n";

export type ConfirmTone = "primary" | "danger";

export interface ConfirmOptions {
  title: string;
  confirmText: string;
  cancelText: string;
  tone: ConfirmTone;
  message: string;
  /** 明细行：要删除的对象、合计释放的空间等。为空时不渲染。 */
  details: string[];
}

export type ConfirmRequest = Partial<Omit<ConfirmOptions, "message">> & {
  message: string;
};

/** 全局确认框状态；由 App 根层的 ConfirmDialog 消费。 */
export const confirmState = ref<ConfirmOptions | null>(null);

let resolveCurrent: ((value: boolean) => void) | null = null;

/** 替代原生 window.confirm：返回用户是否确认。 */
export function confirmAction(message: string, options: Partial<Omit<ConfirmOptions, "message">> = {}): Promise<boolean> {
  if (resolveCurrent) {
    const previous = resolveCurrent;
    resolveCurrent = null;
    previous(false);
  }
  return new Promise<boolean>((resolve) => {
    resolveCurrent = resolve;
    confirmState.value = {
      title: options.title ?? t("dialog.confirm_title"),
      confirmText: options.confirmText ?? t("dialog.ok"),
      cancelText: options.cancelText ?? t("dialog.cancel"),
      tone: options.tone ?? "primary",
      message,
      details: options.details ?? [],
    };
  });
}

export function resolveConfirm(value: boolean): void {
  const resolve = resolveCurrent;
  resolveCurrent = null;
  confirmState.value = null;
  resolve?.(value);
}
