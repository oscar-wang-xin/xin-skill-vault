/**
 * Agent「目录里的 Skill」单条动作：启停、删除、关联、解除关联。
 *
 * 每个动作都要确认、加忙碌锁、提示结果，流程结构一致；放在一处避免四条各写一遍。
 * 所有动作都按条目自己的 Agent 执行（entryAgent），因为弹窗可能跨 Agent 停留。
 */
import { ref } from "vue";

import { t } from "@/i18n";
import { entryAgent, entryDisabled } from "@/lib/agent-entry-list";
import { confirmAction } from "@/lib/confirm";
import type { Agent } from "@/lib/types";
import type {
  AgentDirEntry,
  AgentSkillDeleteRequest,
  AgentSkillDeleteResult,
  AgentSkillLinkRequest,
  AgentSkillToggleRequest,
  AgentSkillUnlinkRequest,
} from "@/services/vault";
import { serviceErrorText } from "@/services/vault";

export interface AgentEntryActionsContext {
  /** 当前选中 Agent，仅作为条目缺少自身信息时的兜底。 */
  current: () => Agent;
  toast(message: string, tone?: "ok" | "warn" | "info"): void;
  /** 抽屉是否正停在这条条目上；删除/解除后要关掉，避免展示已消失的技能。 */
  drawerShows: (agentId: string, slug: string) => boolean;
  closeDrawer(): void;
  // 直接引用 store 的方法类型：重复声明容易出现漂移。
  vault: {
    setAgentSkillEnabled: (req: AgentSkillToggleRequest) => Promise<boolean>;
    deleteAgentSkill: (
      req: AgentSkillDeleteRequest,
      refresh?: boolean,
    ) => Promise<AgentSkillDeleteResult | null>;
    linkAgentSkill: (req: AgentSkillLinkRequest) => Promise<boolean>;
    unlinkAgentSkill: (req: AgentSkillUnlinkRequest) => Promise<boolean>;
    skills: { slug: string; name: string }[];
  };
}

export const useAgentEntryActions = (ctx: AgentEntryActionsContext) => {
  /** 正在执行动作的条目 id；同一条目同时只允许一个动作。 */
  const entryBusy = ref<string[]>([]);
  const busyEntry = (id: string) => entryBusy.value.includes(id);

  const withEntryBusy = async (id: string, task: () => Promise<void>) => {
    if (busyEntry(id)) return;
    entryBusy.value = [...entryBusy.value, id];
    try {
      await task();
    } finally {
      entryBusy.value = entryBusy.value.filter((item) => item !== id);
    }
  };

  const vaultSkillForEntry = (entry: AgentDirEntry) =>
    ctx.vault.skills.find((skill) => skill.slug === entry.slug);

  /** 启用/停用条目；停用需先确认。 */
  const toggleAgentEntry = async (entry: AgentDirEntry) => {
    const disable = !entryDisabled(entry);
    if (
      disable &&
      !(await confirmAction(t("agents.disable_confirm", { agent: ctx.current().name }), {
        title: t("agents.disable_agent_skills"),
        confirmText: t("agents.disable"),
        tone: "danger",
      }))
    ) {
      return;
    }
    const agent = entryAgent(entry, ctx.current());
    await withEntryBusy(entry.id, async () => {
      const ok = await ctx.vault.setAgentSkillEnabled({
        agentId: agent.id,
        agentName: agent.name,
        agentPath: agent.path,
        slug: entry.slug,
        enabled: !disable,
      });
      ctx.toast(
        ok
          ? disable
            ? t("agents.disabled_in", { agent: agent.name, name: entry.name })
            : t("agents.enabled_in", { agent: agent.name, name: entry.name })
          : serviceErrorText(t("agents.operation_failed_unable_to_modify_the_agent_skill_directory")),
        ok ? "ok" : "warn",
      );
    });
  };

  /** 删除条目：链接只摘链接；真实目录会级联清理其他 Agent 的快捷方式。 */
  const deleteAgentEntry = async (entry: AgentDirEntry) => {
    const agent = entryAgent(entry, ctx.current());
    const isLink = entry.kind === "link";
    const message = isLink
      ? t("agents.delete_confirm", { agent: agent.name, name: entry.name })
      : t("agents.delete_copy_confirm");
    if (
      !(await confirmAction(message, {
        title: t("agents.delete_agent_skills"),
        confirmText: t("agents.delete"),
        tone: "danger",
      }))
    ) {
      return;
    }
    await withEntryBusy(entry.id, async () => {
      const result = await ctx.vault.deleteAgentSkill({
        agentId: agent.id,
        agentName: agent.name,
        agentPath: agent.path,
        slug: entry.slug,
        disabled: entryDisabled(entry),
      });
      if (!result) {
        ctx.toast(serviceErrorText(t("agents.deletion_failed_unable_to_modify_agent_skill_directory")), "warn");
        return;
      }
      if (ctx.drawerShows(agent.id, entry.slug)) ctx.closeDrawer();
      const cascaded = result.cascadedLinks ?? [];
      if (!isLink && cascaded.length) {
        ctx.toast(
          t("agents.delete_copy_done", { name: entry.name, count: cascaded.length, targets: cascaded.join("、") }),
          "info",
        );
        return;
      }
      ctx.toast(
        isLink
          ? t("agents.deleted_from", { agent: agent.name, name: entry.name })
          : t("agents.delete_copy_done_plain", { name: entry.name }),
        "ok",
      );
    });
  };

  /** 把 Agent 本地副本改为指向技能库同名 Skill 的链接。 */
  const linkAgentEntry = async (entry: AgentDirEntry) => {
    const target = vaultSkillForEntry(entry);
    if (!target) {
      ctx.toast(t("agents.no_same_skill", { name: entry.name }), "warn");
      return;
    }
    if (
      !(await confirmAction(t("agents.link_confirm", { name: target.name }), {
        title: t("agents.associated_skill_library"),
        confirmText: t("agents.related"),
        tone: "danger",
      }))
    ) {
      return;
    }
    const agent = entryAgent(entry, ctx.current());
    await withEntryBusy(entry.id, async () => {
      const ok = await ctx.vault.linkAgentSkill({
        agentId: agent.id,
        agentName: agent.name,
        agentPath: agent.path,
        slug: entry.slug,
        disabled: entryDisabled(entry),
      });
      ctx.toast(
        ok
          ? t("agents.linked_to_vault", { name: entry.name })
          : serviceErrorText(t("agents.association_failure_unable_to_create_a_skill_library_link")),
        ok ? "ok" : "warn",
      );
    });
  };

  /* ---------- 解除关联（走弹窗，二选一） ---------- */
  const unlinkEntry = ref<AgentDirEntry | null>(null);
  const unlinkMode = ref<"copy" | "delete">("copy");
  const unlinkBusy = ref(false);

  const openUnlink = (entry: AgentDirEntry) => {
    unlinkEntry.value = entry;
    unlinkMode.value = "copy";
    unlinkBusy.value = false;
  };

  const closeUnlink = () => {
    if (unlinkBusy.value) return;
    unlinkEntry.value = null;
  };

  const confirmUnlink = async () => {
    const entry = unlinkEntry.value;
    if (!entry || unlinkBusy.value) return;
    // 弹窗可能跨 Agent 停留：始终按条目自己的 Agent 执行，不能用当前选中项。
    const agent = entryAgent(entry, ctx.current());
    unlinkBusy.value = true;
    const ok = await ctx.vault.unlinkAgentSkill({
      agentId: agent.id,
      agentName: agent.name,
      agentPath: agent.path,
      slug: entry.slug,
      disabled: entryDisabled(entry),
      mode: unlinkMode.value,
    });
    unlinkBusy.value = false;
    if (!ok) {
      ctx.toast(serviceErrorText(t("agents.failed_to_unlink_agent_skill_directory_cannot_be_modified")), "warn");
      return;
    }
    if (unlinkMode.value === "delete" && ctx.drawerShows(agent.id, entry.slug)) ctx.closeDrawer();
    ctx.toast(
      unlinkMode.value === "copy"
        ? t("agents.copied_unlinked", { name: entry.name })
        : t("agents.unlinked", { name: entry.name }),
      "ok",
    );
    unlinkEntry.value = null;
  };

  return {
    entryBusy,
    busyEntry,
    withEntryBusy,
    vaultSkillForEntry,
    toggleAgentEntry,
    deleteAgentEntry,
    linkAgentEntry,
    unlinkEntry,
    unlinkMode,
    unlinkBusy,
    openUnlink,
    closeUnlink,
    confirmUnlink,
  };
};
