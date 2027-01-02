/**
 * 技能库的「可更新」状态：检查、单个更新、进度标记。
 *
 * 从 LibraryView 抽出来：这段逻辑只关心技能列表与上游提交，
 * 与页面布局无关，单独放便于复用和测试。判定按提交 SHA 比对（见 lib/market-updates），不看版本号。
 */
import { computed, ref, type Ref } from "vue";

import { t } from "@/i18n";
import { beginBatchProgress, finishBatchProgress, updateBatchProgress } from "@/lib/batch-progress";
import { confirmAction } from "@/lib/confirm";
import { loadMarketUpdates, type MarketUpdate } from "@/lib/market-updates";
import { enqueueSkillUpdate, isPendingKey, isRunningKey, queuedToast, skillUpdateQueueSize } from "@/lib/skill-update-queue";
import { setUpdatableSkillCount } from "@/lib/updatable-skills";
import type { MarketItem, Skill } from "@/lib/types";
import { logClientEvent, serviceErrorText } from "@/services/vault";

/** 技能库「批量更新」在队列里的任务键（与单条更新的技能 key 互斥，整批只算一个任务）。 */
const LIBRARY_UPDATE_ALL_KEY = "library:all";

export interface MarketUpdateOptions {
  skills: Ref<Skill[]>;
  /** 更新成功后提示；由调用方决定文案与 toast 实现。 */
  toast: (text: string, tone: "ok" | "warn") => void;
  /** 真正执行更新；返回是否成功。 */
  updateItem: (item: MarketItem) => Promise<boolean>;
}

export function useMarketUpdates({ skills, toast, updateItem }: MarketUpdateOptions) {
  const marketUpdates = ref<MarketUpdate[]>([]);
  const updatingSkillId = ref("");
  const checkingUpdates = ref(false);
  // 检查是异步且可重入的：只让最后一次结果生效。
  let checkSeq = 0;

  const updateFor = (skill: Skill) =>
    marketUpdates.value.find((item) => item.skill.id === skill.id || item.skill.slug === skill.slug);

  /** 这条技能在上游有没有新提交。 */
  const hasUpdate = (skill: Skill) => Boolean(updateFor(skill));

  /** 检查技能库中上游有新提交的技能；force 跳过后端 6 小时缓存强制重查（手动「检查更新」用）。 */
  const checkSkillUpdates = async (force = false) => {
    if (!skills.value.length) return;
    const seq = ++checkSeq;
    checkingUpdates.value = true;
    try {
      const updates = await loadMarketUpdates(skills.value, force);
      if (seq !== checkSeq) return;
      // null = 这次没问成：保留上次的结论与角标，别把「有更新」清成 0。
      if (!updates) return;
      marketUpdates.value = updates;
      setUpdatableSkillCount(updates.length);
    } finally {
      if (seq === checkSeq) checkingUpdates.value = false;
    }
  };

  /**
   * 更新一条技能。更新是独占操作（同一目录不能并发写），所以走串行队列：
   * 正在更新时点另一条不会「没反应」，而是排进队列并给出提示。
   */
  const applySkillUpdate = async (skill: Skill) => {
    const entry = updateFor(skill);
    if (!entry) return;
    const key = skill.slug || skill.id;
    const stage = `skill=${skill.id} slug=${key} repo=${entry.item.repo ?? ""} path=${entry.item.path ?? ""}`;
    void logClientEvent({ scope: "skill-update", message: `stage=click ${stage}` });
    const queued = enqueueSkillUpdate({
      key,
      name: skill.name,
      run: async () => {
        void logClientEvent({ scope: "skill-update", message: `stage=run_start ${stage} queue=${skillUpdateQueueSize()}` });
        updatingSkillId.value = skill.id;
        try {
          const ok = await updateItem(entry.item);
          void logClientEvent({ scope: "skill-update", message: `stage=update_item_done ${stage} ok=${ok}` });
          if (!ok) {
            const reason = serviceErrorText(t("common.update_failed_unknown_reason"));
            toast(t("library.update_failed_named", { name: skill.name, error: reason }), "warn");
            return false;
          }
          marketUpdates.value = marketUpdates.value.filter((item) => item.skill.slug !== skill.slug);
          setUpdatableSkillCount(marketUpdates.value.length);
          toast(t("library.updated_named", { name: skill.name }), "ok");
          return true;
        } finally {
          void logClientEvent({ scope: "skill-update", message: `stage=run_finally ${stage}` });
          updatingSkillId.value = "";
        }
      },
    });
    // 已经在跑 / 已在队列里：不重复排队，也不弹提示（按钮上已显示「更新中 / 排队中」）。
    if (queued && isPendingKey(key)) toast(queuedToast(skill.name), "ok");
  };

  /** 是否正在批量更新（含排队中）。 */
  const batchUpdating = computed(
    () => isRunningKey(LIBRARY_UPDATE_ALL_KEY) || isPendingKey(LIBRARY_UPDATE_ALL_KEY),
  );

  /**
   * 批量更新全部有更新的技能（技能库工具栏的「更新」按钮）。
   *
   * 整批作为队列里的一个任务串行执行：与单条更新互斥，不会并发写同一目录；
   * 过程中显示批量进度条，结束后汇总一条提示（逐条不弹 toast，免得刷屏）。
   */
  const applyAllSkillUpdates = async () => {
    const list = skills.value.filter((skill) => hasUpdate(skill));
    if (!list.length) {
      toast(t("library.no_updatable_skills"), "ok");
      return;
    }
    if (batchUpdating.value) {
      toast(t("library.update_all_running"), "ok");
      return;
    }
    const confirmed = await confirmAction(t("library.update_all_confirm", { count: list.length }), {
      title: t("library.update_all_title"),
      confirmText: t("library.update"),
    });
    if (!confirmed) return;

    const queued = enqueueSkillUpdate({
      key: LIBRARY_UPDATE_ALL_KEY,
      name: t("library.update_all_name", { count: list.length }),
      run: async () => {
        let failed = 0;
        let done = 0;
        beginBatchProgress(t("library.update_all_name", { count: list.length }), list.length, t("batch.processing"));
        try {
          for (const skill of list) {
            const entry = updateFor(skill);
            if (entry) {
              updatingSkillId.value = skill.id;
              try {
                const ok = await updateItem(entry.item);
                if (ok) {
                  marketUpdates.value = marketUpdates.value.filter((item) => item.skill.slug !== skill.slug);
                  setUpdatableSkillCount(marketUpdates.value.length);
                } else {
                  failed++;
                }
              } catch {
                failed++;
              } finally {
                updatingSkillId.value = "";
              }
            }
            done++;
            updateBatchProgress(done, skill.name);
          }
        } finally {
          finishBatchProgress();
        }
        toast(
          failed ? t("library.update_partial", { count: failed }) : t("library.updated_count", { count: list.length }),
          failed ? "warn" : "ok",
        );
        return failed === 0;
      },
    });
    // 前面还有别的更新在跑：已入队，明确告诉用户「排在后面」。
    if (queued && isPendingKey(LIBRARY_UPDATE_ALL_KEY)) toast(t("library.update_all_queued", { count: list.length }), "ok");
  };

  return {
    marketUpdates,
    updatingSkillId,
    checkingUpdates,
    updateFor,
    hasUpdate,
    checkSkillUpdates,
    applySkillUpdate,
    batchUpdating,
    applyAllSkillUpdates,
  };
}
