/**
 * 技能库的批量动作：启停、删除、打标签。
 *
 * 三个动作都要确认 + 进度提示 + 结束清空选择，流程一致，放在一处避免各写一遍。
 * 选中集合与勾选状态由页面持有，这里只读。
 */
import { t } from "@/i18n";
import { beginBatchProgress, finishBatchProgress, updateBatchProgress, withBatchProgress } from "@/lib/batch-progress";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";
import type { Skill } from "@/lib/types";
import { serviceErrorText, type UninstallResult } from "@/services/vault";

/** 只声明本文件用到的成员；vault 直接传 store 实例。 */
export interface LibraryBulkContext {
  checkedSkills: Skill[];
  checkedCount: number;
  selectNone(): void;
  toast(message: string, tone?: "ok" | "warn" | "info"): void;
  vault: {
    setSkillsEnabled(ids: string[], enabled: boolean): Promise<UninstallResult | null>;
    deleteSkills(ids: string[]): Promise<UninstallResult | null>;
    saveSkillTags(id: string, tags: string[], refresh?: boolean): Promise<boolean>;
    refreshAudit(): Promise<unknown>;
  };
}

/** 批量启用或停用；停用前需确认。 */
export const bulkSetEnabled = async (ctx: LibraryBulkContext, enabled: boolean) => {
  if (!ctx.checkedCount) return;
  if (
    !enabled &&
    !(await confirmAction(t("library.batch_disable_confirm", { count: ctx.checkedCount }), {
      title: t("library.disable_skills_in_batches"),
      confirmText: t("library.deactivate"),
      tone: "danger",
    }))
  ) {
    return;
  }
  const result = await withBatchProgress(
    enabled ? t("library.enable_skills_in_batches") : t("library.disable_skills_in_batches"),
    () => ctx.vault.setSkillsEnabled(ctx.checkedSkills.map((s) => s.id), enabled),
    0,
    t("library.updating_skill_status"),
  );
  if (!result) {
    ctx.toast(t("library.batch_failed", { error: serviceErrorText(t("library.backend_is_unavailable")) }), "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ctx.toast(
      t("library.batch_done", {
        count: result.removed ?? 0,
        failed: errors.length,
        error: errors[0]?.message ?? t("library.unknown_error"),
      }),
      "warn",
    );
  } else {
    ctx.toast(
      enabled
        ? t("library.batch_enabled_count", { count: result.removed ?? 0 })
        : t("library.batch_disabled_count", { count: result.removed ?? 0 }),
      "ok",
    );
  }
  ctx.selectNone();
};

/** 批量删除到回收站；会连带清理 Agent 里的快捷方式，结果里单独提示。 */
export const bulkDelete = async (ctx: LibraryBulkContext) => {
  if (!ctx.checkedCount) return;
  if (
    !(await confirmAction(t("library.batch_delete_confirm", { count: ctx.checkedCount }), {
      title: t("library.delete_skills_in_batches"),
      confirmText: t("library.delete"),
      tone: "danger",
    }))
  ) {
    return;
  }
  const result = await withBatchProgress(
    t("library.delete_skills_in_batches"),
    () => ctx.vault.deleteSkills(ctx.checkedSkills.map((s) => s.id)),
    0,
    t("library.moving_to_trash"),
  );
  if (!result) {
    ctx.toast(t("library.batch_failed", { error: serviceErrorText(t("library.backend_is_unavailable")) }), "warn");
    return;
  }
  const errors = result.errors ?? [];
  const removedLinks = result.removedLinks ?? [];
  if (errors.length) {
    ctx.toast(
      t("library.batch_done", {
        count: result.removed ?? 0,
        failed: errors.length,
        error: errors[0]?.message ?? t("library.unknown_error"),
      }),
      "warn",
    );
  } else if (removedLinks.length) {
    ctx.toast(
      t("library.delete_done_with_links", {
        name: t("library.batch_count", { count: result.removed ?? 0 }),
        count: removedLinks.length,
        targets: removedLinks.join("、"),
      }),
      "info",
    );
  } else {
    ctx.toast(t("library.batch_deleted", { count: result.removed ?? 0 }), "ok");
  }
  ctx.selectNone();
};

/** 批量打标签：输入框按逗号分隔，逐条写入并显示进度。 */
export const bulkTag = async (ctx: LibraryBulkContext) => {
  if (!ctx.checkedCount) return;
  const raw = await promptAction({
    title: t("library.set_tags_in_batches"),
    message: t("library.set_tags_message", { count: ctx.checkedCount }),
    label: t("library.tag"),
    placeholder: t("library.multiple_tags_are_separated_by_commas"),
    maxLength: 200,
  });
  if (raw === null) return;
  const tags = raw
    .split(/[,，]/)
    .map((tag) => tag.trim())
    .filter(Boolean);
  const targets = [...ctx.checkedSkills];
  let ok = 0;
  beginBatchProgress(t("library.set_tags_in_batches"), targets.length, t("library.preparing_update"));
  try {
    for (const [index, skill] of targets.entries()) {
      updateBatchProgress(index, t("library.updating_skill", { name: skill.name }));
      if (await ctx.vault.saveSkillTags(skill.id, tags, false)) ok += 1;
      updateBatchProgress(index + 1);
    }
  } finally {
    finishBatchProgress();
  }
  await ctx.vault.refreshAudit();
  ctx.toast(t("library.tags_updated", { ok, total: targets.length }), ok === targets.length ? "ok" : "warn");
};
