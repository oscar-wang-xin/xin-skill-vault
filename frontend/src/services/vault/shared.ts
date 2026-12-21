/**
 * 后端服务的薄适配层：各域模块共用的错误捕获与失败状态。
 *
 * 页面只依赖 `@/services/vault`（桶文件），不直接 import 生成的 bindings；
 * 浏览器单独预览（没有 Wails 运行时）时，调用会抛错，由调用方决定是否降级。
 */
import { ref } from "vue";

import { t } from "@/i18n";

export interface ServiceFailure {
  code: string;
  message: string;
  detail?: string;
  at: number;
}

/** 最近一次后端调用失败；页面可据此显示具体原因，而不是只显示“失败”。 */
export const lastServiceError = ref<ServiceFailure | null>(null);
export const serviceErrors = ref<ServiceFailure[]>([]);

/** 记下一次后端调用失败；各域模块共用同一份环形缓冲。 */
export function captureServiceError(error: unknown): void {
  const raw = error as { code?: unknown; message?: unknown; detail?: unknown } | null;
  const failure: ServiceFailure = {
    code: typeof raw?.code === "string" ? raw.code : "E_UNKNOWN",
    message: typeof raw?.message === "string" ? raw.message : String(error ?? t("common.backend_call_failed")),
    detail: typeof raw?.detail === "string" ? raw.detail : undefined,
    at: Date.now(),
  };
  lastServiceError.value = failure;
  serviceErrors.value = [failure, ...serviceErrors.value].slice(0, 30);
}

export function serviceErrorText(fallback: string): string {
  const failure = lastServiceError.value;
  // 浏览器预览下 Wails 绑定抛出的错误没有 message，此时直接给兜底文案，
  // 否则界面会显示一个只有冒号的空提示。
  if (!failure || !failure.message) return fallback;
  return failure.detail ? `${failure.message}：${failure.detail}` : failure.message;
}
