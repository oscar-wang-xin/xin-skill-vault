/**
 * 技能库的「可更新」状态：检查、单个更新、进度标记。
 *
 * 从 LibraryView 抽出来：这段逻辑只关心技能列表与上游提交，
 * 与页面布局无关，单独放便于复用和测试。判定按提交 SHA 比对（见 lib/market-updates），不看版本号。
 */
import { ref, type Ref } from "vue";

import { t } from "@/i18n";
import { loadMarketUpdates, type MarketUpdate } from "@/lib/market-updates";
import { enqueueSkillUpdate, isPendingKey, queuedToast, skillUpdateQueueSize } from "@/lib/skill-update-queue";
import { setUpdatableSkillCount } from "@/lib/updatable-skills";
import type { MarketItem, Skill } from "@/lib/types";
import { logClientEvent, serviceErrorText } from "@/services/vault";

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

  return {
    marketUpdates,
    updatingSkillId,
    checkingUpdates,
    updateFor,
    hasUpdate,
    checkSkillUpdates,
    applySkillUpdate,
  };
}
