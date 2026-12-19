/**
 * 分发场景：一组技能 × 一组 Agent 的配方，用来一键重放。
 *
 * 和「组合」不同：组合是常驻的技能集合，会一直出现在技能库里；
 * 场景只是一份操作配方，用来重放「上次那样分发」，不进入任何列表。
 *
 * 存在本地：场景是操作偏好，不是技能库数据。技能或 Agent 被删后，
 * 执行时按当前库存过滤，并在卡片上提示失效项。
 */
import { t } from "@/i18n";

export type DistributeSceneMode = "link" | "copy";

export interface DistributeSceneRun {
  ok: number;
  failed: number;
  at: string;
}

export interface DistributeScene {
  id: string;
  name: string;
  skillIds: string[];
  agentIds: string[];
  mode: DistributeSceneMode;
  createdAt: string;
  lastRun?: DistributeSceneRun;
}

const STORAGE_KEY = "xsv2-distribute-scenes-v1";
const MAX_SCENES = 20;

function read(): DistributeScene[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter((item): item is DistributeScene => {
      const scene = item as DistributeScene | null;
      return (
        !!scene &&
        typeof scene.id === "string" &&
        typeof scene.name === "string" &&
        Array.isArray(scene.skillIds) &&
        Array.isArray(scene.agentIds) &&
        (scene.mode === "link" || scene.mode === "copy")
      );
    });
  } catch {
    return [];
  }
}

function write(scenes: DistributeScene[]): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(scenes));
  } catch {
    // 配额或隐私模式：场景不是关键数据，写不进去就算了。
  }
}

export function loadScenes(): DistributeScene[] {
  return read().sort((a, b) => b.createdAt.localeCompare(a.createdAt));
}

/** 默认名：与卡片上的摘要一致（`3 技能 · 2 Agent`）；英文界面同样走 i18n。 */
export function sceneSummary(skillCount: number, agentCount: number): string {
  return t("ui.scene_meta", { skills: skillCount, agents: agentCount });
}

export interface SaveSceneInput {
  name?: string;
  skillIds: readonly string[];
  agentIds: readonly string[];
  mode: DistributeSceneMode;
}

/**
 * 保存场景。技能或 Agent 为空返回 null；
 * 技能集合 + Agent 集合 + 方式完全相同的直接复用，不新增。
 */
export function saveScene(input: SaveSceneInput): DistributeScene | null {
  const skillIds = [...new Set(input.skillIds)];
  const agentIds = [...new Set(input.agentIds)];
  if (!skillIds.length || !agentIds.length) return null;

  const scenes = loadScenes();
  const signature = JSON.stringify({ skillIds: [...skillIds].sort(), agentIds: [...agentIds].sort(), mode: input.mode });
  const existing = scenes.find(
    (scene) =>
      JSON.stringify({
        skillIds: [...scene.skillIds].sort(),
        agentIds: [...scene.agentIds].sort(),
        mode: scene.mode,
      }) === signature,
  );
  if (existing) return existing;

  const scene: DistributeScene = {
    id: `ds_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`,
    name: (input.name || "").trim() || sceneSummary(skillIds.length, agentIds.length),
    skillIds,
    agentIds,
    mode: input.mode,
    createdAt: new Date().toISOString(),
  };
  write([scene, ...scenes].slice(0, MAX_SCENES));
  return scene;
}

export function removeScene(id: string): void {
  write(loadScenes().filter((scene) => scene.id !== id));
}

/** 记录一次执行结果，卡片上显示「上次：12 成功」这类摘要。 */
export function touchScene(id: string, ok: number, failed: number): void {
  const scenes = loadScenes();
  const target = scenes.find((scene) => scene.id === id);
  if (!target) return;
  target.lastRun = { ok, failed, at: new Date().toISOString() };
  write(scenes);
}

export interface SceneResolution {
  skillIds: string[];
  agentIds: string[];
  /** 场景里引用了、但当前库里已经没有的技能数。 */
  missingSkills: number;
  /** 场景里引用了、但当前不可用（未探测或已停用）的 Agent 数。 */
  missingAgents: number;
  usable: boolean;
}

/** 按当前库存过滤场景，算出还能分发多少、失效多少。 */
export function resolveScene(
  scene: DistributeScene,
  skills: ReadonlyArray<{ id: string }>,
  agents: ReadonlyArray<{ id: string }>,
): SceneResolution {
  const skillSet = new Set(skills.map((item) => item.id));
  const agentSet = new Set(agents.map((item) => item.id));
  const skillIds = scene.skillIds.filter((id) => skillSet.has(id));
  const agentIds = scene.agentIds.filter((id) => agentSet.has(id));
  return {
    skillIds,
    agentIds,
    missingSkills: scene.skillIds.length - skillIds.length,
    missingAgents: scene.agentIds.length - agentIds.length,
    usable: skillIds.length > 0 && agentIds.length > 0,
  };
}
