/**
 * 提示词页的导入 / 导出：按分类（或全部）导出 Markdown，或从目录导入。
 */
import { ref, type Ref } from "vue";

import { t } from "@/i18n";
import { withBatchProgress } from "@/lib/batch-progress";
import { useUiStore } from "@/stores/ui";
import {
  exportPrompts,
  importPrompts,
  pickDirectory,
} from "@/services/vault";
import type { usePromptData } from "./usePromptData";

type PromptData = ReturnType<typeof usePromptData>;

export interface PromptTransferState {
  /** 当前选中的分类；导出只导这个分类，"all" 表示全部。 */
  category: Ref<string>;
}

export function usePromptTransfer(promptData: PromptData, state: PromptTransferState) {
  const ui = useUiStore();
  const { refreshPrompts } = promptData;
  const { category } = state;

  const exporting = ref(false);
  const importing = ref(false);

  /** 导出当前分类（或全部）的全部版本文件。 */
  const exportPromptsRun = async () => {
    if (exporting.value) return;
    exporting.value = true;
    try {
      const dir = await pickDirectory("prompt-export");
      if (!dir) return;
      const res = await exportPrompts({
        dir,
        category: category.value === "all" ? "" : category.value,
      });
      if (!res) {
        ui.toast(t("prompts.export_failed"), "warn");
        return;
      }
      ui.toast(t("prompts.exported_prompts", { count: res.count, path: res.path || dir }), "ok");
    } finally {
      exporting.value = false;
    }
  };

  /** 从一个目录导入提示词；ID 冲突会换新 ID，内容相同则跳过。 */
  const importPromptsRun = async () => {
    if (importing.value) return;
    importing.value = true;
    try {
      const dir = await pickDirectory("prompt-import");
      if (!dir) return;
      const res = await withBatchProgress(t("prompts.import_prompts"), () => importPrompts(dir));
      if (!res) {
        ui.toast(t("prompts.import_failed"), "warn");
        return;
      }
      await refreshPrompts();
      const failed = res.failed?.length ?? 0;
      ui.toast(
        t("prompts.imported_prompts", { imported: res.imported, skipped: res.skipped, failed }),
        failed ? "warn" : "ok",
      );
    } finally {
      importing.value = false;
    }
  };

  return { exporting, importing, exportPromptsRun, importPromptsRun };
}
