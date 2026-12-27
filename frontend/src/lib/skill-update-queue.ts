/**
 * 技能写操作的统一互斥 / 串行队列。
 *
 * 更新、安装、卸载、网址安装、Agent 目录「解除链接并复制」等写操作都会改技能目录：
 * 两个后端写操作并发跑会互相覆盖同一目录。这里按「技能 slug / 技能 id / 目录 URL」
 * 作为互斥键做 FIFO 串行，不同键可以并行，不拖慢别的技能。
 *
 * 更新是「下载 + 解压 + 覆盖目录」的独占操作，且多个更新同时跑会让排队提示与列表
 * 状态错乱，所以更新任务统一占用 GLOBAL_KEY，与所有技能写互斥。此前「正在更新时
 * 点另一个更新」直接 return —— 用户看到的就是「点了没反应」；现在排进队列、跑完
 * 自动接下一个，并对外暴露排队状态，让按钮能显示「排队中」。
 *
 * 除 enqueueSkillUpdate 外，installSkillWriteGuard() 给 Pinia vault store 的目录写
 * 动作套上同一把锁，覆盖不经更新队列的跨页面写操作（例如 Agent 页解除链接并复制）。
 */
import { reactive } from "vue";

import { t } from "@/i18n";

/** 整库写或目标尚未确定的写操作占用这个键，与所有单技能写互斥。 */
export const SKILL_WRITE_GLOBAL_KEY = "*";

/** 一条排队中的更新任务。 */
interface QueueJob {
  /** 技能的唯一标识（slug 或 id），用于判断「这一条是否已在队列里」。 */
  key: string;
  /** 展示名，排队提示用。 */
  name: string;
  run: () => Promise<boolean>;
}

interface WriteJob {
  key: string;
  run: () => Promise<unknown>;
  done: (value: unknown) => void;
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
const writeJobs: WriteJob[] = [];
const activeKeys = new Set<string>();
let globalActive = false;
/** 仅在当前同步调用链内标记外层写锁，用来识别同一写操作内部的嵌套调用。 */
let currentOwner: WriteJob | null = null;
let guardInstalled = false;
let guardInstalling: Promise<void> | null = null;

/** 正在跑或排队中的更新任务 key 集合（判断某一行该显示「更新中 / 排队中」）。 */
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

function canStart(job: WriteJob): boolean {
  if (job.key === SKILL_WRITE_GLOBAL_KEY) return !globalActive && activeKeys.size === 0;
  return !globalActive && !activeKeys.has(job.key);
}

function pumpWrites(): void {
  if (globalActive) return;
  let started = true;
  while (started) {
    started = false;
    for (let i = 0; i < writeJobs.length; i++) {
      const job = writeJobs[i];
      if (!canStart(job)) continue;
      writeJobs.splice(i, 1);
      if (job.key === SKILL_WRITE_GLOBAL_KEY) globalActive = true;
      else activeKeys.add(job.key);
      void runWrite(job);
      if (job.key === SKILL_WRITE_GLOBAL_KEY) return;
      started = true;
      break;
    }
  }
}

function releaseWrite(job: WriteJob): void {
  if (job.key === SKILL_WRITE_GLOBAL_KEY) globalActive = false;
  else activeKeys.delete(job.key);
  // 交给下一轮事件循环，避免长链同步递归。
  queueMicrotask(() => pumpWrites());
}

async function runWrite(job: WriteJob): Promise<void> {
  const prevOwner = currentOwner;
  currentOwner = job;
  let result: Promise<unknown>;
  try {
    // 同步调用 job.run()，让紧接其后的嵌套 store 动作能看到外层锁；
    // await 之前必须还原，避免别的异步事件误判为同一个锁。
    result = Promise.resolve(job.run());
  } catch {
    currentOwner = prevOwner;
    releaseWrite(job);
    job.done(undefined);
    return;
  }
  currentOwner = prevOwner;
  let value: unknown = undefined;
  try {
    value = await result;
  } catch {
    /* 单个任务失败不影响后续任务；失败提示由调用方负责。 */
  } finally {
    releaseWrite(job);
    job.done(value);
  }
}

/**
 * 排入一条技能写操作。同一互斥键按 FIFO 串行，不同键可并行。
 * 任务异常时 resolve undefined（调用方按失败处理，不留未处理的 Promise）。
 */
export function enqueueSkillWrite<T>(key: string, run: () => Promise<T>): Promise<T | undefined> {
  void installSkillWriteGuard();
  // 已经在外层写锁的同步调用链里（例如更新内部调用 store 安装动作），直接执行避免自锁。
  if (currentOwner) return Promise.resolve().then(run).catch(() => undefined);
  return new Promise<T | undefined>((resolve) => {
    writeJobs.push({ key, run, done: (value) => resolve(value as T | undefined) });
    pumpWrites();
  });
}

/** 串行跑更新队列：一次只执行一条，真实的技能写互斥由 installSkillWriteGuard 负责。 */
function pumpUpdates(): void {
  if (skillUpdateQueue.running || !jobs.length) return;
  const job = jobs.shift() as QueueJob;
  skillUpdateQueue.pending = skillUpdateQueue.pending.filter((key) => key !== job.key);
  skillUpdateQueue.running = job.key;
  void (async () => {
    try {
      await job.run();
    } catch {
      /* 单个任务失败不影响后续任务；失败提示由调用方负责。 */
    } finally {
      skillUpdateQueue.running = "";
      queueMicrotask(pumpUpdates);
    }
  })();
}

/**
 * 排入一条更新任务。同一条重复点击不会重复排队。
 * 返回 true 表示已入队，false 表示同 key 已在跑或已排队。
 */
export function enqueueSkillUpdate(job: QueueJob): boolean {
  if (skillUpdateQueue.running === job.key) {
    return false; // 已经在跑，不重复
  }
  if (skillUpdateQueue.pending.includes(job.key)) {
    return false; // 已经在队列里
  }
  // 不再套 enqueueSkillWrite 全局锁：updateMarketItem 内部调用已守卫的
  // installSkillsSh / installSiteSkill / installMarket，双层锁会互相等待造成
  // 「更新中」永久不结束并锁死后续所有技能写操作。
  jobs.push(job);
  skillUpdateQueue.pending.push(job.key);
  pumpUpdates();
  return true;
}

/** 队列里还有多少条更新（含正在跑的）。 */
export function skillUpdateQueueSize(): number {
  return jobs.length + (skillUpdateQueue.running ? 1 : 0);
}

type VaultStore = Record<string, unknown>;

const GUARDED_ACTIONS = [
  "installSkillsSh",
  "installSiteSkill",
  "installMarket",
  // updateMarketItem 是编排动作：它内部调用 installSkillsSh / installSiteSkill /
  // installMarket（均已被守卫），再包一层会与内层同 key 写锁自死锁。
  "uninstallMarket",
  "deleteSkill",
  "deleteSkills",
  "unlinkAgentSkill",
  "linkAgentSkill",
  "deleteAgentSkill",
  "importArchive",
  "restoreSkillVersion",
  "saveSkillContent",
] as const;

const slugOfSkillId = (store: VaultStore, skillId: unknown): string => {
  if (typeof skillId !== "string" || !skillId) return SKILL_WRITE_GLOBAL_KEY;
  const skills = store.skills as { id: string; slug: string }[] | undefined;
  return skills?.find((s) => s.id === skillId)?.slug || skillId;
};

/** 从不同写动作的入参里取出被修改的技能目录标识。 */
function writeKeyFor(store: VaultStore, action: string, args: unknown[]): string {
  const req = args[0] as Record<string, unknown> | undefined;
  switch (action) {
    case "installSkillsSh":
      return String(req?.skillId || SKILL_WRITE_GLOBAL_KEY);
    case "installSiteSkill":
      return String(req?.url || SKILL_WRITE_GLOBAL_KEY);
    case "installMarket":
      // 网址安装通常还没有 slug：按整库写处理，避免撞上未知目标目录。
      return String(req?.slug || SKILL_WRITE_GLOBAL_KEY);
    case "updateMarketItem":
      return String(req?.slug || req?.name || SKILL_WRITE_GLOBAL_KEY);
    case "uninstallMarket":
    case "deleteSkill":
    case "restoreSkillVersion":
    case "saveSkillContent":
      return slugOfSkillId(store, req);
    case "deleteSkills": {
      const ids = (req as { skillIds?: string[] } | undefined)?.skillIds;
      return ids?.length === 1 ? slugOfSkillId(store, ids[0]) : SKILL_WRITE_GLOBAL_KEY;
    }
    case "unlinkAgentSkill":
    case "linkAgentSkill":
    case "deleteAgentSkill":
      // Agent 页「解除链接并复制」会从技能库读目录再写入，必须与同一技能的更新互斥。
      return String(req?.slug || SKILL_WRITE_GLOBAL_KEY);
    default:
      return SKILL_WRITE_GLOBAL_KEY;
  }
}

/**
 * 给 vault store 的目录写动作套上统一互斥锁。
 *
 * 在 Pinia 就绪后只装一次；没有 Pinia（单元测试）时安全跳过。装上之后，任何页面
 * 对这些动作的调用都会先过同一把锁，无需逐个页面重复改写。
 */
export function installSkillWriteGuard(): Promise<void> {
  if (guardInstalled) return Promise.resolve();
  if (guardInstalling) return guardInstalling;
  guardInstalling = (async () => {
    const { getActivePinia } = await import("pinia");
    if (!getActivePinia()) return;
    const { useVault } = await import("@/stores/vault");
    const store = useVault() as unknown as VaultStore;
    for (const action of GUARDED_ACTIONS) {
      const original = store[action];
      if (typeof original !== "function") continue;
      if ((original as { __skillWriteGuard?: boolean }).__skillWriteGuard) continue;
      const guarded = (...args: unknown[]) =>
        enqueueSkillWrite(writeKeyFor(store, action, args), () =>
          (original as (...a: unknown[]) => Promise<unknown>).apply(store, args));
      (guarded as { __skillWriteGuard?: boolean }).__skillWriteGuard = true;
      store[action] = guarded;
    }
    guardInstalled = true;
  })().finally(() => {
    guardInstalling = null;
  });
  return guardInstalling;
}

// App 启动时 via app-meta 预加载本模块：Pinia 建好后自动装配一次全局写守卫。
queueMicrotask(() => void installSkillWriteGuard());

/** 排队提示文案：正在跑 A，B 已排队。 */
export function queuedToast(name: string): string {
  return t("market.update_queued", { name });
}
