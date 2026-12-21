/**
 * Agent 页的弹层：新增 / 编辑 Agent、添加技能、扫描发现目录与扫描失败提示。
 *
 * 弹层状态与它自己的表单校验都在这里，页面只负责把状态绑到模板上；
 * 真正改数据的动作（导入、删除、分发）在 useAgentOperations。
 */
import { computed, ref, type Ref } from "vue";

import { t } from "@/i18n";
import { INTERNAL_AGENT_ID } from "@/composables/agents/useAgentSkillScope";
import type { Agent, Skill } from "@/lib/types";
import { discoverAgentDirs, openAgentDir, serviceErrorText, type DiscoveredAgentDirDTO } from "@/services/vault";
import type { useUiStore } from "@/stores/ui";
import type { useVault } from "@/stores/vault";

const NEW_COLORS = ["#2563EB", "#0E9F74", "#B45309", "#7C3AED", "#DB2777", "#0891B2"];

export type AgentModalKind = "" | "new-agent" | "edit-agent" | "add-skill" | "import-mode";

export interface AgentDialogsOptions {
  ui: ReturnType<typeof useUiStore>;
  vault: ReturnType<typeof useVault>;
  previewMode: boolean;
  current: Ref<Agent>;
  agentId: Ref<string>;
  rememberAgent: (id: string) => void;
  /** 技能库勾选，新增/切换 Agent 后要清空。 */
  checked: Ref<string[]>;
  /** 「添加技能」在浏览器预览下补进某个 Agent 的本地记录。 */
  extra: Ref<Record<string, string[]>>;
  /** `${skillId}:${agentId}`：已从该 Agent 删除的行。 */
  removed: Ref<string[]>;
  skillsOf: (agentId: string) => Skill[];
}

export function useAgentDialogs({
  ui,
  vault,
  previewMode,
  current,
  agentId,
  rememberAgent,
  checked,
  extra,
  removed,
  skillsOf,
}: AgentDialogsOptions) {
  /* ---------- 弹层 ---------- */

  const modal = ref<AgentModalKind>("");
  const draftName = ref("");
  const draftPath = ref("");
  const picked = ref<string[]>([]);
  const skillQuery = ref("");
  const addMode = ref<"link" | "copy">("link");
  const addSkillBusy = ref(false);

  const closeModal = () => {
    modal.value = "";
  };

  const openNewAgent = () => {
    draftName.value = "";
    draftPath.value = "";
    modal.value = "new-agent";
  };

  const openEditAgent = () => {
    draftName.value = current.value.name;
    draftPath.value = current.value.path;
    modal.value = "edit-agent";
  };

  /** 在资源管理器中打开当前 Agent 的技能目录；失败时给出提示。 */
  const openCurrentAgentDir = async () => {
    const opened = await openAgentDir(current.value.path);
    if (!opened) ui.toast(t("agents.unable_to_open_skill_directory"), "warn");
  };

  const openAddSkill = () => {
    picked.value = [];
    skillQuery.value = "";
    addMode.value = vault.distributeMode;
    addSkillBusy.value = false;
    modal.value = "add-skill";
  };

  const submitAgent = async () => {
    const name = draftName.value.trim();
    const path = draftPath.value.trim();
    if (!name) {
      ui.toast(t("agents.please_fill_in_the_agent_name"), "warn");
      return;
    }
    if (!path) {
      ui.toast(t("agents.please_fill_in_the_skill_directory_path"), "warn");
      return;
    }
    if (modal.value === "edit-agent") {
      const target = vault.agentDirs.find((a) => a.id === current.value.id);
      if (!target) {
        ui.toast(t("agents.agent_directory_does_not_exist"), "warn");
        return;
      }
      vault.upsertAgentDir({ ...target, name, path });
      await vault.refreshAgentDetection();
      ui.toast(t("agents.name_updated", { name }), "ok");
    } else {
      const id = `agent-${Date.now().toString(36)}`;
      const short = name.replace(/[^A-Za-z0-9]/g, "").slice(0, 2).toUpperCase() || "AG";
      vault.upsertAgentDir({
        id,
        name,
        short,
        color: NEW_COLORS[vault.agentDirs.length % NEW_COLORS.length],
        path,
        enabled: true,
        detected: true,
        kind: "user",
      });
      await vault.refreshAgentDetection();
      agentId.value = id;
      rememberAgent(id);
      checked.value = [];
      ui.toast(t("agents.added_agent", { name, path }), "ok");
    }
    closeModal();
  };

  /** 扫描本机：刷新已装状态，并找出清单外、还没纳管的技能目录 */
  const scanning = ref(false);

  /** 扫描失败的目录名，最多列两个，其余用「等 N 个」收口。 */
  const scanErrorPaths = computed(() => {
    const list = vault.agentScanErrors;
    if (!list.length) return "";
    const names = list.slice(0, 2).map((item) => item.path.split(/[\\/]/).filter(Boolean).pop() || item.path);
    const joined = names.join(t("agents.scan_error_sep"));
    return list.length > names.length ? t("agents.scan_error_more", { names: joined }) : joined;
  });

  /**
   * 同一批读不了的目录只提醒一次：把路径排好拼成签名，关掉时记下来。
   * 修好之后错误清空、或者又冒出新的目录，签名就会变，提示会重新出现。
   */
  const SCAN_ERRORS_DISMISSED_KEY = "xsv2-scan-errors-dismissed";

  const scanErrorSignature = computed(() =>
    vault.agentScanErrors.map((item) => item.path).sort().join("\n"),
  );

  const dismissedScanErrors = ref(readDismissedScanErrors());

  function readDismissedScanErrors(): string {
    try {
      return localStorage.getItem(SCAN_ERRORS_DISMISSED_KEY) ?? "";
    } catch {
      return "";
    }
  }

  const showScanErrors = computed(
    () => scanErrorSignature.value !== "" && scanErrorSignature.value !== dismissedScanErrors.value,
  );

  const dismissScanErrors = () => {
    const signature = scanErrorSignature.value;
    if (!signature) return;
    dismissedScanErrors.value = signature;
    try {
      localStorage.setItem(SCAN_ERRORS_DISMISSED_KEY, signature);
    } catch {
      // 存不进去只影响下次启动，不阻断本次关闭
    }
  };
  /** 扫描发现、可一键添加的目录；为空时不弹窗。 */
  const discovered = ref<DiscoveredAgentDirDTO[]>([]);
  const scanHost = async () => {
    if (scanning.value) return;
    scanning.value = true;
    await vault.refreshAgentDetection();
    await vault.scanAgentDirs();
    // 主动发现：从磁盘找所有技能目录，能捞出清单里没收录的 Agent。
    const found = (await discoverAgentDirs()) ?? [];
    discovered.value = found.filter((dir) => !dir.known);
    scanning.value = false;

    const detected = vault.agents.filter((a) => a.detected && a.id !== INTERNAL_AGENT_ID);
    if (discovered.value.length) {
      // 有未知目录时优先让用户确认，添加后再进入 Agent。
      ui.toast(t("agents.discovered_dirs", { count: discovered.value.length }), "info");
      return;
    }
    if (!detected.length) {
      ui.toast(t("agents.the_scan_is_completed_and_no_available_agent_directory_is_detect"), "info");
      return;
    }
    agentId.value = detected[0].id;
    rememberAgent(agentId.value);
    checked.value = [];
    const names = detected.slice(0, 3).map((a) => a.name).join("、");
    ui.toast(t("agents.scan_detected", { count: detected.length, names, more: detected.length > 3 ? t("agents.more_suffix") : "" }), "ok");
  };

  /** 把扫描发现的目录加进 Agent 配置。 */
  const addDiscovered = async (dir: DiscoveredAgentDirDTO) => {
    const id = dir.presetId || `agent-${Date.now().toString(36)}`;
    const short = dir.name.replace(/[^A-Za-z0-9]/g, "").slice(0, 2).toUpperCase() || "AG";
    vault.upsertAgentDir({
      id,
      name: dir.name,
      short,
      color: NEW_COLORS[vault.agentDirs.length % NEW_COLORS.length],
      path: dir.path,
      enabled: true,
      detected: true,
      kind: dir.presetId ? "system" : "user",
    });
    discovered.value = discovered.value.filter((item) => item.path !== dir.path);
    await vault.refreshAgentDetection();
    agentId.value = id;
    rememberAgent(id);
    checked.value = [];
    ui.toast(t("agents.added_agent", { name: dir.name, path: dir.path }), "ok");
  };

  /** 一次性添加扫描出的全部目录。 */
  const addAllDiscovered = async () => {
    const batch = [...discovered.value];
    for (const dir of batch) {
      await addDiscovered(dir);
    }
  };

  /** 还没进这个 Agent 的技能 */
  const addableSkills = computed<Skill[]>(() => {
    const q = skillQuery.value.trim().toLowerCase();
    return vault.skills
      .filter((s) => !skillsOf(current.value.id).some((x) => x.id === s.id))
      .filter((s) => !q || `${s.name} ${s.slug} ${s.group}`.toLowerCase().includes(q));
  });

  /**
   * 与技能库行一致：目录名作主标题，SKILL.md 的 name 不同才作为标签补在后面。
   *
   * SKILL.md 的 name 允许重复（同一技能装了两份、目录名不同），列表按目录区分行；
   * 只看 name 会让人以为出现了重复项。
   */

  const allAddableSelected = computed(
    () => addableSkills.value.length > 0 && addableSkills.value.every((s) => picked.value.includes(s.id)),
  );
  const someAddableSelected = computed(() => addableSkills.value.some((s) => picked.value.includes(s.id)));

  const toggleAllAddable = () => {
    const ids = addableSkills.value.map((s) => s.id);
    if (allAddableSelected.value) {
      const visible = new Set(ids);
      picked.value = picked.value.filter((id) => !visible.has(id));
      return;
    }
    picked.value = [...new Set([...picked.value, ...ids])];
  };

  const submitAddSkill = async () => {
    if (addSkillBusy.value) return;
    if (!picked.value.length) {
      ui.toast(t("agents.select_the_skills_to_be_added_first"), "warn");
      return;
    }
    addSkillBusy.value = true;
    const added = [...picked.value];
    try {
      const result = await vault.distributeToAgents(added, [current.value.id], addMode.value);
      if (!result) {
        if (!previewMode) {
          ui.toast(t("agents.add_failed", { error: serviceErrorText(t("agents.unable_to_write_to_the_agent_directory")) }), "warn");
          picked.value = [];
          return;
        }
        extra.value = {
          ...extra.value,
          [current.value.id]: [...new Set([...(extra.value[current.value.id] ?? []), ...added])],
        };
        ui.toast(t("agents.recorded_preview", { count: added.length }), "info");
      } else {
        // 写入目录后强制重新扫描，避免复用启动阶段尚未完成的旧结果。
        await vault.scanAgentDirs(true);
        removed.value = removed.value.filter(
          (key) => !added.some((id) => key.startsWith(`${id}:`)),
        );
        if ((result.errors ?? []).length) {
          ui.toast(t("agents.add_failed", { error: result.errors?.[0]?.message ?? t("agents.unknown_error") }), "warn");
        } else {
          ui.toast(t("agents.distributed_count", { count: added.length, agent: current.value.name }), "ok");
        }
      }
      picked.value = [];
      closeModal();
    } finally {
      addSkillBusy.value = false;
    }
  };

  return {
    modal,
    draftName,
    draftPath,
    picked,
    skillQuery,
    addMode,
    addSkillBusy,
    closeModal,
    openNewAgent,
    openEditAgent,
    openCurrentAgentDir,
    openAddSkill,
    submitAgent,
    scanning,
    scanErrorPaths,
    showScanErrors,
    dismissScanErrors,
    discovered,
    scanHost,
    addDiscovered,
    addAllDiscovered,
    addableSkills,
    allAddableSelected,
    someAddableSelected,
    toggleAllAddable,
    submitAddSkill,
  };
}
