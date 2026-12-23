/**
 * 技能更新的串行队列。
 *
 * 更新是「下载 + 解压 + 覆盖目录」的独占操作：同时跑两个会互相覆盖同一个技能目录，
 * 所以刻意不做并发。但此前「正在更新时点另一个更新」是直接 return —— 用户看到的就是
 * 「点了没反应」。这里把点击排进队列，一次只跑一个，跑完自动接下一个，并对外暴露
 * 排队状态，让按钮能显示「排队中」而不是装作没点。
 */
import { reactive } from "vue";

import { t } from "@/i18n";

/** 一条排队中的更新任务。 */
interface QueueJob {
  /** 技能的唯一标识（slug 或 id），用于判断「这一条是否已在队列里」。 */
  key: string;
  /** 展示名，排队提示用。 */
  name: string;
  run: () => Promise<boolean>;
}

export interface SkillUpdateQueueState {
  /** 正在跑的任务 key；空 = 空闲。 */
  running: string;
  /** 排队等待的任务（按点击顺序）。 */
  pending: string[];
}

export const skillUpdateQueue = reactive<SkillUpdateQueueState>({
  running: "",
  pending: [],
});

const jobs: QueueJob[] = [];

/** 正在跑或排队中的任务 key 集合（判断某一行该显示「更新中 / 排队中」）。 */
export function queuedSkillKeys(): string[] {
  return skillUpdateQueue.running
    ? [skillUpdateQueue.running, ...skillUpdateQueue.pending]
    : [...skillUpdateQueue.pending];
}

/** 这条是否正在跑（而非排队）。 */
export function isRunningKey(key: string): boolean {
  return skillUpdateQueue.running === key;
}

/** 这条是否在排队（尚未开始）。 */
export function isPendingKey(key: string): boolean {
  return skillUpdateQueue.pending.includes(key);
}

/**
 * 排入一条更新任务。同一条重复点击不会重复排队。
 * 返回 true 表示已入队（或已在队列中），false 表示刚被拒（例如同 key 已排队）。
 */
export function enqueueSkillUpdate(job: QueueJob): boolean {
  if (skillUpdateQueue.running === job.key) {
    return false; // 已经在跑，不重复
  }
  if (skillUpdateQueue.pending.includes(job.key)) {
    return false; // 已经在队列里
  }
  jobs.push(job);
  skillUpdateQueue.pending.push(job.key);
  void pump();
  return true;
}

/** 队列里还有多少条（含正在跑的）。 */
export function skillUpdateQueueSize(): number {
  return jobs.length;
}

async function pump(): Promise<void> {
  if (skillUpdateQueue.running) return; // 已有任务在跑，跑完会自己接
  const job = jobs.shift();
  if (!job) return;
  skillUpdateQueue.pending = skillUpdateQueue.pending.filter((key) => key !== job.key);
  skillUpdateQueue.running = job.key;
  try {
    await job.run();
  } catch {
    /* 单个任务失败不影响后续排队任务；失败提示由 run 自己负责 */
  } finally {
    skillUpdateQueue.running = "";
    // 还有就接着跑下一条（不递归，交给下一轮事件循环，避免长链同步调用）
    if (jobs.length) {
      queueMicrotask(() => void pump());
    }
  }
}

/** 排队提示文案：正在跑 A，B 已排队。 */
export function queuedToast(name: string): string {
  return t("market.update_queued", { name });
}
