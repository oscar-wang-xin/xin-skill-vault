/**
 * 提示词页的分类动作：重命名、新建、删除。
 *
 * 分类名写进每个版本文件，改完必须刷新提示词列表，否则卡片还显示旧名。
 */
import type { Ref } from "vue";

import { t } from "@/i18n";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";
import { useUiStore } from "@/stores/ui";
import {
  createPromptCategory,
  deletePromptCategory,
  renamePromptCategory,
} from "@/services/vault";
import type { CatNode, PromptDraft, usePromptData } from "./usePromptData";

type PromptData = ReturnType<typeof usePromptData>;

export interface PromptCategoryState {
  /** 当前选中的分类；重命名 / 删除后要跟着改，避免停在一个不存在的分类上。 */
  category: Ref<string>;
  /** 编辑器草稿：新建分类后可以直接选中它。 */
  draft: Ref<PromptDraft>;
}

export function usePromptCategories(promptData: PromptData, state: PromptCategoryState) {
  const ui = useUiStore();
  const { categoryList, toCategory, refreshPrompts } = promptData;
  const { category, draft } = state;

  const editCategory = async (c: CatNode) => {
    const raw = await promptAction({
      title: t("prompts.rename_category"),
      message: t("prompts.rename_category_message", { name: c.name }),
      label: t("prompts.category_name"),
      value: c.name,
      placeholder: t("prompts.support_parent_child"),
      maxLength: 80,
    });
    if (raw === null || raw.trim() === c.name) return;
    const next = raw.trim();
    const data = await renamePromptCategory({ name: c.name, newName: next.trim() });
    if (data === null) {
      ui.toast(t("prompts.rename_failed_the_target_category_already_exists_or_the_director"), "warn");
      return;
    }
    categoryList.value = data.map(toCategory);
    if (category.value === c.name) category.value = next.trim();
    // 分类名是写进每个版本文件的，改完要让提示词列表跟上，否则卡片还显示旧名。
    await refreshPrompts();
    ui.toast(t("prompts.renamed", { name: next.trim() }), "ok");
  };

  const addCategory = async (selectForDraft = false) => {
    const raw = await promptAction({
      title: t("prompts.new_category"),
      message: t("prompts.support_using_parent_child_to_create_hierarchical_classification"),
      label: t("prompts.category_name"),
      placeholder: t("prompts.for_example_writing_long_article"),
      maxLength: 80,
    });
    if (!raw) return;
    const name = raw.trim();
    const data = await createPromptCategory(name);
    if (data === null) {
      ui.toast(t("prompts.failed_to_create_a_new_category_the_category_already_exists_or_t"), "warn");
      return;
    }
    categoryList.value = data.map(toCategory);
    if (selectForDraft) draft.value.category = name;
    ui.toast(t("prompts.category_created", { name }), "ok");
  };

  const deleteCategory = async (c: CatNode) => {
    if (!(await confirmAction(t("prompts.confirm_delete_category", { name: c.name }), {
      title: t("prompts.delete_category"),
      confirmText: t("prompts.delete"),
      tone: "danger",
    }))) return;
    const data = await deletePromptCategory(c.name);
    if (data === null) {
      ui.toast(t("prompts.there_are_prompt_words_in_the_category_and_cannot_be_deleted"), "warn");
      return;
    }
    categoryList.value = data.map(toCategory);
    if (category.value === c.name) category.value = "all";
    ui.toast(t("prompts.category_deleted", { name: c.name }), "ok");
  };

  return { editCategory, addCategory, deleteCategory };
}
