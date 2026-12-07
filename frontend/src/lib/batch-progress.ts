import { reactive } from "vue";

import { t } from "@/i18n";

export interface BatchProgressState {
  open: boolean;
  title: string;
  label: string;
  total: number;
  done: number;
}

/** 全局批量操作进度；所有批量任务都通过同一个模态层展示。 */
export const batchProgress = reactive<BatchProgressState>({
  open: false,
  title: "",
  label: "",
  total: 0,
  done: 0,
});

export function beginBatchProgress(title: string, total = 0, label = t("common.preparing")) {
  batchProgress.open = true;
  batchProgress.title = title;
  batchProgress.total = Math.max(0, total);
  batchProgress.done = 0;
  batchProgress.label = label;
}

export function updateBatchProgress(done: number, label?: string) {
  batchProgress.done = Math.max(0, done);
  if (label !== undefined) batchProgress.label = label;
}

export function finishBatchProgress() {
  batchProgress.open = false;
  batchProgress.label = "";
}

export async function withBatchProgress<T>(
  title: string,
  task: () => Promise<T>,
  total = 0,
  label = t("common.processing"),
): Promise<T> {
  beginBatchProgress(title, total, label);
  try {
    return await task();
  } finally {
    finishBatchProgress();
  }
}
