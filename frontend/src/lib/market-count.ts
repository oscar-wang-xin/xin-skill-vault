/**
 * 市场中 Skill 的总数，供侧栏「资源」徽标使用。
 *
 * 进入资源页时由市场面板写入；持久化到本地，下次启动不必等网络就能显示上次的数字。
 */
import { ref } from "vue";

const MARKET_COUNT_KEY = "xsv2-market-count-v1";

const readStored = (): number => {
  try {
    const value = Number(localStorage.getItem(MARKET_COUNT_KEY));
    return Number.isFinite(value) && value > 0 ? Math.floor(value) : 0;
  } catch {
    return 0;
  }
};

export const marketSkillCount = ref(readStored());

export function setMarketSkillCount(total: number) {
  const next = Number.isFinite(total) && total > 0 ? Math.floor(total) : 0;
  if (marketSkillCount.value === next) return;
  marketSkillCount.value = next;
  try {
    localStorage.setItem(MARKET_COUNT_KEY, String(next));
  } catch {
    /* 本地存储不可用不影响本次展示 */
  }
}