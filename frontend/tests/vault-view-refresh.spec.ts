/**
 * store 层的 in-flight 合并与批量刷新开关。
 *
 * 这几处一旦回归都是静默的：批量导入会退回「每条都全量刷新」，
 * 并发刷新会各自开一轮，await 之后读到的还是旧数字。
 */
import { flushPromises } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

const listSkillsStrict = vi.fn();
const listAudit = vi.fn(async () => []);
const listPromptCount = vi.fn(async () => 0);
const importAgentSkill = vi.fn();
const pingBackend = vi.fn();
const scanSkills = vi.fn(async () => 0);
// refreshFromBackend 会把整条载入链跑完，这里的每个后端调用都得有替身，
// 否则会真的去碰 Wails 绑定（jsdom 里没有）。
const listTagColors = vi.fn(async () => []);
const listProjects = vi.fn(async () => []);
const listSkillGroups = vi.fn(async () => []);
const getAgentCatalog = vi.fn(async () => []);
const getAgentDirState = vi.fn(async () => null);
const getLinkMode = vi.fn(async () => "");
const detectAgents = vi.fn(async () => []);
const scanAgentDirs = vi.fn(async () => null);

vi.mock("@/services/vault", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/services/vault")>();
  return {
    ...actual,
    listSkillsStrict: (...args: unknown[]) => listSkillsStrict(...args),
    listAudit: (...args: unknown[]) => listAudit(...args),
    listPromptCount: (...args: unknown[]) => listPromptCount(...args),
    importAgentSkill: (...args: unknown[]) => importAgentSkill(...args),
    pingBackend: (...args: unknown[]) => pingBackend(...args),
    scanSkills: (...args: unknown[]) => scanSkills(...args),
    listTagColors: (...args: unknown[]) => listTagColors(...args),
    listProjects: (...args: unknown[]) => listProjects(...args),
    listSkillGroups: (...args: unknown[]) => listSkillGroups(...args),
    getAgentCatalog: (...args: unknown[]) => getAgentCatalog(...args),
    getAgentDirState: (...args: unknown[]) => getAgentDirState(...args),
    getLinkMode: (...args: unknown[]) => getLinkMode(...args),
    detectAgents: (...args: unknown[]) => detectAgents(...args),
    scanAgentDirs: (...args: unknown[]) => scanAgentDirs(...args),
  };
});

import { useVault } from "@/stores/vault";
import { agentActions } from "@/stores/vault-agents";

/** 后端列表返回值：只关心「被调了几次」。 */
const skillList = () => [] as never;

describe("vault refreshViewData in-flight merge", () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
    listSkillsStrict.mockReset();
    listAudit.mockReset().mockResolvedValue([]);
    listPromptCount.mockReset().mockResolvedValue(0);
  });

  const readyStore = () => {
    const vault = useVault();
    vault.backendLoaded = true;
    return vault;
  };

  it("collapses concurrent refreshes into one running plus one follow-up round", async () => {
    const vault = readyStore();
    const releases: Array<() => void> = [];
    listSkillsStrict.mockImplementation(
      () => new Promise((resolve) => releases.push(() => resolve(skillList()))),
    );

    const first = vault.refreshViewData("skills");
    const second = vault.refreshViewData("skills");
    const third = vault.refreshViewData("skills");
    await flushPromises();
    // 三次并发只开了一轮
    expect(listSkillsStrict).toHaveBeenCalledTimes(1);

    releases.shift()!();
    await flushPromises();
    // 脏标记合并成补跑一轮，而不是两轮
    expect(listSkillsStrict).toHaveBeenCalledTimes(2);

    releases.shift()!();
    await Promise.all([first, second, third]);
    expect(listSkillsStrict).toHaveBeenCalledTimes(2);
    expect(vault.backendLoaded).toBe(true);
  });

  it("resolves in-flight callers only after the round that includes their scope", async () => {
    const vault = readyStore();
    const releases: Array<() => void> = [];
    listSkillsStrict.mockImplementation(
      () => new Promise((resolve) => releases.push(() => resolve(skillList()))),
    );

    let firstDone = false;
    let secondDone = false;
    const first = vault.refreshViewData("skills").then(() => { firstDone = true; });
    const second = vault.refreshViewData("skills").then(() => { secondDone = true; });
    await flushPromises();

    releases.shift()!();
    await flushPromises();
    // 第一轮跑完、补跑还在进行：第二个调用方不能被提前唤醒（它的 scope 还没刷过）
    expect(secondDone).toBe(false);
    expect(firstDone).toBe(false);

    releases.shift()!();
    await Promise.all([first, second]);
    expect(secondDone).toBe(true);
    expect(firstDone).toBe(true);
  });

  it("clears the dirty flag when a round throws so the next round is a single one", async () => {
    const vault = readyStore();
    const rejects: Array<() => void> = [];
    listSkillsStrict.mockImplementationOnce(
      () => new Promise((_, reject) => rejects.push(() => reject(new Error("boom")))),
    );

    const first = vault.refreshViewData("skills");
    void vault.refreshViewData("skills"); // 记脏
    await flushPromises();
    rejects.shift()!();
    await expect(first).rejects.toThrow("boom");

    listSkillsStrict.mockReset();
    listSkillsStrict.mockImplementation(async () => skillList());
    await vault.refreshViewData("skills");
    expect(listSkillsStrict).toHaveBeenCalledTimes(1);
  });

  it("keeps in-flight state per store instance (a rebuilt pinia starts clean)", async () => {
    const vault = readyStore();
    const rejects: Array<() => void> = [];
    listSkillsStrict.mockImplementationOnce(
      () => new Promise((_, reject) => rejects.push(() => reject(new Error("boom")))),
    );
    const first = vault.refreshViewData("skills");
    void vault.refreshViewData("skills"); // 旧实例留下脏标记
    await flushPromises();
    rejects.shift()!();
    await expect(first).rejects.toThrow("boom");

    // HMR / 测试里的新实例：不能继承上一份实例的 pending，否则第一次刷新会多跑一轮
    setActivePinia(createPinia());
    const fresh = useVault();
    fresh.backendLoaded = true;
    listSkillsStrict.mockReset();
    listSkillsStrict.mockImplementation(async () => skillList());
    await fresh.refreshViewData("skills");
    expect(listSkillsStrict).toHaveBeenCalledTimes(1);
  });
});

describe("vault importAgentSkill refresh flag", () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
    listSkillsStrict.mockReset().mockResolvedValue(skillList());
    listAudit.mockReset().mockResolvedValue([]);
    importAgentSkill.mockReset().mockResolvedValue({ skillId: "sk_1", slug: "demo", action: "imported" });
  });

  const request = { agentId: "claude", agentName: "Claude Code", agentPath: "C:\\a", slug: "demo" };

  it("does not reload the library inside a batch loop", async () => {
    const vault = useVault();
    await vault.importAgentSkill(request, false);
    await vault.importAgentSkill(request, false);

    expect(importAgentSkill).toHaveBeenCalledTimes(2);
    // 两次批量导入都不该重拉整库
    expect(listSkillsStrict).not.toHaveBeenCalled();

    await vault.importAgentSkill(request);
    expect(listSkillsStrict).toHaveBeenCalledTimes(1);
  });

  it("has exactly one importAgentSkill definition (the one on the store)", () => {
    // agentActions 里那份同名 action 会被 stores/vault.ts 的同名属性覆盖，
    // 改了不生效——这类重复已删掉，域动作里不该再出现 importAgentSkill。
    expect(Object.keys(agentActions)).not.toContain("importAgentSkill");
    expect(typeof useVault().importAgentSkill).toBe("function");
  });
});

describe("vault refreshFromBackend re-entry", () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
    listSkillsStrict.mockReset().mockResolvedValue(skillList());
    listAudit.mockReset().mockResolvedValue([]);
    listPromptCount.mockReset().mockResolvedValue(0);
    scanSkills.mockReset().mockResolvedValue(0);
    pingBackend.mockReset();
  });

  it("waits for the running load, then really scans once more", async () => {
    const vault = useVault();
    const releasePing: Array<() => void> = [];
    pingBackend.mockImplementation(
      () => new Promise((resolve) => releasePing.push(() => resolve({ ok: true } as never))),
    );

    const first = vault.refreshFromBackend(true);
    let secondCount: number | null = null;
    const second = vault.refreshFromBackend(true).then((count) => {
      secondCount = count;
      return count;
    });
    await flushPromises();
    // 在途时重入：立刻返回是错的（调用方会以为扫描完了）
    expect(secondCount).toBeNull();
    expect(pingBackend).toHaveBeenCalledTimes(1);

    // 第一轮跑完 → 期间要求的强制扫描补跑一轮
    releasePing.shift()!();
    await flushPromises();
    expect(pingBackend).toHaveBeenCalledTimes(2);
    expect(secondCount).toBeNull();

    releasePing.shift()!();
    await Promise.all([first, second]);
    expect(secondCount).toBe(0);
    expect(scanSkills).toHaveBeenCalledTimes(2);
  });
});
