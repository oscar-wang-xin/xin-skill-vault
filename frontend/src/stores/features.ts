import { ref } from "vue";
import { defineStore } from "pinia";

import type { AppConfigDTO } from "@/services/vault";

/**
 * 可选模块开关。默认全部允许；设置页写入后立即同步到导航页，
 * 不需要刷新或重新打开应用。
 */
export const useFeatureStore = defineStore("features", () => {
  const disableRecommend = ref(false);
  const disablePromptTips = ref(false);

  function apply(cfg: Pick<AppConfigDTO, "disableRecommend" | "disablePromptTips">) {
    disableRecommend.value = Boolean(cfg.disableRecommend);
    disablePromptTips.value = Boolean(cfg.disablePromptTips);
  }

  return { disableRecommend, disablePromptTips, apply };
});
