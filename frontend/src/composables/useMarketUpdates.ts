/**
 * 技能库的「市场可更新」状态：检查、单个更新、进度标记。
 *
 * 从 LibraryView 抽出来：这段逻辑只关心技能列表与市场条目，
 * 与页面布局无关，单独放便于复用和测试。
 */
import { ref, type Ref } from "vue";

import { t } from "@/i18n";
import { loadMarketUpdates, type MarketUpdate } from "@/lib/market-updates";
import type { MarketItem, Skill } from "@/lib/types";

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

  /** 检查技能库中可在市场找到的新版本；refreshMarket 会强制刷新市场清单。 */
  const checkSkillUpdates = async (refreshMarket = false) => {
    if (!skills.value.length) return;
    const seq = ++checkSeq;
    checkingUpdates.value = true;
    try {
      const updates = await loadMarketUpdates(skills.value, refreshMarket);
      if (seq !== checkSeq) return;
      marketUpdates.value = updates;
      const bySlug = new Map(updates.map((entry) => [entry.skill.slug, entry.item.version]));
      for (const skill of skills.value) {
        const latest = bySlug.get(skill.slug);
        if (latest) skill.latest = latest;
        else if (skill.latest) delete skill.latest;
      }
    } finally {
      if (seq === checkSeq) checkingUpdates.value = false;
    }
  };

  const applySkillUpdate = async (skill: Skill) => {
    if (updatingSkillId.value) return;
    const entry = updateFor(skill);
    if (!entry) return;
    updatingSkillId.value = skill.id;
    try {
      const ok = await updateItem(entry.item);
      if (!ok) {
        toast(t("library.update_failed_named", { name: skill.name }), "warn");
        return;
      }
      marketUpdates.value = marketUpdates.value.filter((item) => item.skill.slug !== skill.slug);
      const current = skills.value.find((item) => item.slug === skill.slug);
      if (current) delete current.latest;
      toast(t("library.updated_named", { name: skill.name }), "ok");
    } finally {
      updatingSkillId.value = "";
    }
  };

  return { marketUpdates, updatingSkillId, checkingUpdates, updateFor, checkSkillUpdates, applySkillUpdate };
}
