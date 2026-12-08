/**
 * Agent 目录与分发动作：扫描、启停、删除、链接/解除、导入、批量移除。
 *
 * 以对象形式导出，由 stores/vault.ts 展开进 Pinia actions；方法用显式的
 * `this` 上下文约束，避免把整个 Store 类型引进来造成循环依赖。
 */
import { t } from "@/i18n";
import { notifyVaultChanged } from "@/lib/vault-events";
import {
  deleteAgentSkill as deleteAgentSkillBackend,
  distributeSkills,
  importAgentSkill as importAgentSkillBackend,
  linkAgentSkill as linkAgentSkillBackend,
  listSkillsStrict,
  removeDistribution,
  repairAgentLink as repairAgentLinkBackend,
  scanAgentDirs as scanAgentDirsBackend,
  setAgentSkillEnabled as setAgentSkillEnabledBackend,
  unlinkAgentSkill as unlinkAgentSkillBackend,
  type AgentDirEntry,
  type AgentFinding,
  type AgentSkillDeleteRequest,
  type AgentSkillDeleteResult,
  type AgentSkillLinkRequest,
  type AgentSkillRepairLinkRequest,
  type AgentSkillRequest,
  type AgentSkillResult,
  type AgentSkillToggleRequest,
  type AgentSkillUnlinkRequest,
  type DistributeResult,
  type RemoveDistributionResult,
  type ScanAgentDirsResult,
  type SkillDTO,
} from "@/services/vault";
import type { Agent, AgentDir } from "@/lib/types";

/** 同一时刻只跑一次目录扫描；force 时等待上一次再重跑。 */
let agentScanInFlight: Promise<ScanAgentDirsResult | null> | null = null;

export interface VaultAgentsContext {
  /** 前端合并后的 Agent 目录（预置 + 用户 + override），不是后端 DTO。 */
  agentDirs: AgentDir[];
  agentEntries: AgentDirEntry[];
  agentEntriesLoaded: boolean;
  findings: AgentFinding[];
  linkMode: string;
  distributeMode: "link" | "copy";
  agentImportMode: "keep" | "link" | "ask";
  agents: Agent[];
  replaceSkills(list: SkillDTO[] | null): void;
  syncAgentCounts(): void;
  scanAgentDirs(force?: boolean): Promise<ScanAgentDirsResult | null>;
  scanAgentDirsTask(): Promise<ScanAgentDirsResult | null>;
}

export const agentActions = {
  /** 对比已探测并启用的 Agent 目录；返回 null 表示后端不可用。 */
  async scanAgentDirs(this: VaultAgentsContext, force = false): Promise<ScanAgentDirsResult | null> {
    if (agentScanInFlight) {
      if (!force) return agentScanInFlight;
      await agentScanInFlight.catch(() => null);
    }
    const task = this.scanAgentDirsTask();
    agentScanInFlight = task;
    try {
      return await task;
    } finally {
      if (agentScanInFlight === task) agentScanInFlight = null;
    }
  },

  async scanAgentDirsTask(this: VaultAgentsContext): Promise<ScanAgentDirsResult | null> {
    const targets = this.agentDirs
      .filter((dir) => dir.enabled && dir.detected && dir.path)
      .map((dir) => ({ id: dir.id, name: dir.name, path: dir.path }));
    if (!targets.length) {
      this.agentEntries = [];
      this.agentEntriesLoaded = true;
      return { findings: [], entries: [], scanned: 0, same: 0, errors: [] };
    }
    const result = await scanAgentDirsBackend({ targets });
    if (result) {
      this.findings = result.findings ?? [];
      this.agentEntries = result.entries ?? [];
      // 扫描会按目录实际内容对账 skill_agents；立即回读，保证分配数量和筛选同步。
      const list = await listSkillsStrict({ limit: -1 });
      if (list) {
        this.replaceSkills(list);
        this.syncAgentCounts();
      }
    }
    this.agentEntriesLoaded = true;
    return result;
  },

  /** 只启用/禁用某个 Agent 目录内的技能。 */
  async setAgentSkillEnabled(this: VaultAgentsContext, req: AgentSkillToggleRequest): Promise<boolean> {
    const ok = await setAgentSkillEnabledBackend(req);
    if (ok) {
      await this.scanAgentDirs();
      const list = await listSkillsStrict({ limit: -1 });
      this.replaceSkills(list);
    }
    return ok;
  },

  /** 只删除某个 Agent 目录内的技能副本。 */
  async deleteAgentSkill(
    this: VaultAgentsContext,
    req: AgentSkillDeleteRequest,
    refresh = true,
  ): Promise<AgentSkillDeleteResult | null> {
    const result = await deleteAgentSkillBackend(req);
    if (result && refresh) {
      await this.scanAgentDirs();
      const list = await listSkillsStrict({ limit: -1 });
      this.replaceSkills(list);
    }
    return result;
  },

  /** 把目标已缺失的 Agent 链接重新指向技能库同名 Skill。 */
  async repairAgentLink(this: VaultAgentsContext, req: AgentSkillRepairLinkRequest): Promise<boolean> {
    const ok = await repairAgentLinkBackend(req);
    if (ok) {
      await this.scanAgentDirs();
      const list = await listSkillsStrict({ limit: -1 });
      this.replaceSkills(list);
    }
    return ok;
  },

  /** 把 Agent 本地技能改为技能库链接。 */
  async linkAgentSkill(this: VaultAgentsContext, req: AgentSkillLinkRequest): Promise<boolean> {
    const ok = await linkAgentSkillBackend(req);
    if (ok) {
      await this.scanAgentDirs();
      const list = await listSkillsStrict({ limit: -1 });
      this.replaceSkills(list);
    }
    return ok;
  },

  /** 解除 Agent 技能与技能库的链接。 */
  async unlinkAgentSkill(this: VaultAgentsContext, req: AgentSkillUnlinkRequest): Promise<boolean> {
    const ok = await unlinkAgentSkillBackend(req);
    if (ok) {
      await this.scanAgentDirs();
      const list = await listSkillsStrict({ limit: -1 });
      this.replaceSkills(list);
    }
    return ok;
  },

  /** 从 Agent 目录移除分发；返回 null 表示后端不可用。 */
  async removeFromAgent(
    this: VaultAgentsContext,
    skillIds: string[],
    agentId: string,
  ): Promise<RemoveDistributionResult | null> {
    const result = await removeDistribution({ skillIds, agentId });
    if (result) {
      const list = await listSkillsStrict({ limit: -1 });
      this.replaceSkills(list);
      notifyVaultChanged("all");
    }
    return result;
  },

  /** 把 Agent 目录里的技能复制回技能库。 */
  async importAgentSkill(this: VaultAgentsContext, request: AgentSkillRequest): Promise<AgentSkillResult | null> {
    const result = await importAgentSkillBackend(request);
    if (result) {
      const list = await listSkillsStrict({ limit: -1 });
      this.replaceSkills(list);
      notifyVaultChanged("all");
    }
    return result;
  },

  /** 设置新分发的默认方式；同时写本地，后端由设置页保存。 */
  setDistributeMode(this: VaultAgentsContext, mode: "link" | "copy") {
    this.distributeMode = mode;
    localStorage.setItem("xsv2-distribute-mode", mode);
  },

  /** 选择导入 Agent 技能时默认的处理方式。 */
  setAgentImportMode(this: VaultAgentsContext, mode: "keep" | "link" | "ask") {
    this.agentImportMode = mode;
    localStorage.setItem("xsv2-agent-import-mode", mode);
  },
};

/** 分发到自定义目录：与 Agent 分发共用同一后端接口，目标 kind 为 dir。 */
export const directoryActions = {
  async distributeToDir(
    this: VaultAgentsContext,
    skillIds: string[],
    path: string,
    mode: "link" | "copy",
  ): Promise<DistributeResult | null> {
    const trimmed = path.trim();
    if (!trimmed) return null;
    const result = await distributeSkills({
      skillIds,
      targets: [{ id: `dir:${trimmed}`, name: t("common.custom_directory"), path: trimmed, kind: "dir" }],
      mode,
      linkMode: this.linkMode,
      overwrite: false,
    });
    if (result) {
      const list = await listSkillsStrict({ limit: -1 });
      this.replaceSkills(list);
      notifyVaultChanged("all");
    }
    return result;
  },
};
