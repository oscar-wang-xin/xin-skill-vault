/**
 * 提示词页的筛选层：搜索（防抖）、分类与排序，以及卡片的渲染行缓存。
 */
import { computed, onBeforeUnmount, ref, watch } from "vue";

import { t } from "@/i18n";
import { promptHit, promptMatches, type PromptHit } from "@/lib/prompt-search";
import { sortPrompts, type PromptSortBy, type SortDir } from "@/lib/prompt-sort";
import type { PromptRecord } from "@/lib/sample-data";
import type { usePromptData } from "./usePromptData";

type PromptData = ReturnType<typeof usePromptData>;

export function usePromptFilters(data: PromptData) {
  const { list, categoryOf, bodyOf } = data;

  const category = ref("all");
  /** 输入框绑定的原始输入；query 是防抖后的查询词，筛选与命中都读它。 */
  const searchInput = ref("");
  const query = ref("");
  const SEARCH_DEBOUNCE_MS = 150;
  let searchTimer: number | undefined;
  watch(searchInput, (value) => {
    if (searchTimer) window.clearTimeout(searchTimer);
    searchTimer = window.setTimeout(() => {
      searchTimer = undefined;
      query.value = value;
    }, SEARCH_DEBOUNCE_MS);
  });
  onBeforeUnmount(() => {
    if (searchTimer) window.clearTimeout(searchTimer);
  });
  const sortBy = ref<PromptSortBy>("updated");
  const sortDir = ref<SortDir>("desc");

  /** 当前搜索的命中信息；没有搜索词时不显示。 */
  const hitOf = (p: PromptRecord) => (query.value.trim() ? promptHit(p, query.value) : null);

  /** 命中位置的人话标签，让用户知道「为什么这条被搜出来」。 */
  const hitWhereOf = (hit: PromptHit | null) => {
    if (!hit) return "";
    switch (hit.where) {
      case "title":
        return t("prompts.hit_title");
      case "tag":
        return t("prompts.hit_tag");
      case "version":
        return t("prompts.hit_version_title", { tag: `v${hit.version ?? 1}` });
      default:
        return t("prompts.hit_version_body", { tag: `v${hit.version ?? 1}` });
    }
  };

  /**
   * 卡片徽章的文案 / 提示 / 配色；没有分数时返回 null。
   *
   * 分数（score / level）由 ListPrompts 的 DTO 一并带回，不再单独拉一次 ListPromptScores。
   * 示例数据 / 服务不可用时没有分数：整枚徽章不显示，不报错也不占位。
   */
  const scoreBadge = (p: PromptRecord): { text: string; tip: string; cls: string } | null => {
    if (!p.level) return null;
    const score = p.score ?? 0;
    return {
      text: t("prompts.score_badge", { score }),
      tip: t("prompts.score_tip", { score, level: p.level }),
      cls: `pc-score lv-${p.level.toLowerCase()}`,
    };
  };

  const visiblePrompts = computed(() => {
    const q = query.value;
    const filtered = list.value.filter((p) => {
      if (category.value !== "all" && categoryOf(p) !== category.value) return false;
      return promptMatches(p, q);
    });

    return sortPrompts(filtered, sortBy.value, sortDir.value, categoryOf);
  });

  /**
   * 卡片渲染数据：命中片段、评分徽标、正文都只算一次。
   *
   * 模板里原来每个卡片要调 5 次 hitOf（每次都把所有版本正文 toLowerCase + indexOf）
   * 和 4 次 scoreBadge；现在按行缓存，查询词或列表变化时才重算。
   */
  const cardRows = computed(() =>
    visiblePrompts.value.map((p) => {
      const hit = hitOf(p);
      return {
        p,
        hit,
        hitWhere: hitWhereOf(hit),
        badge: scoreBadge(p),
        body: bodyOf(p),
      };
    }),
  );

  return { category, searchInput, sortBy, sortDir, visiblePrompts, cardRows };
}
