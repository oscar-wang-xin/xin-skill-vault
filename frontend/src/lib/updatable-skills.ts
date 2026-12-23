/**
 * 技能库「可更新」数量，供侧栏「技能库」旁的角标使用。
 *
 * 由技能库页 / 总览页的更新检查写入（数据来自后端的上游提交比对）；
 * 持久化到 localStorage，下次启动不等检查就能先显示上次的数字。
 */
import { ref } from "vue";

const UPDATABLE_COUNT_KEY = "xsv2-updatable-skill-count-v1";

const readStored = (): number => {
  try {
    const value = Number(localStorage.getItem(UPDATABLE_COUNT_KEY));
    return Number.isFinite(value) && value > 0 ? Math.floor(value) : 0;
  } catch {
    return 0;
  }
};

export const updatableSkillCount = ref(readStored());

export function setUpdatableSkillCount(total: number) {
  const next = Number.isFinite(total) && total > 0 ? Math.floor(total) : 0;
  if (updatableSkillCount.value === next) return;
  updatableSkillCount.value = next;
  try {
    localStorage.setItem(UPDATABLE_COUNT_KEY, String(next));
  } catch {
    /* 本地存储不可用不影响本次展示 */
  }
}
