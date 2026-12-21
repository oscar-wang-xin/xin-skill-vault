/**
 * 技能库的仓库动作：单条启停/收藏/删除、导入导出、刷新、URL 安装与健康面板。
 *
 * 每个动作都要「确认 → 调后端 → 按结果提示」，流程结构一致；
 * 放这里之后页面只剩布局与事件绑定。批量动作见 useLibrarySelection。
 */
import { computed, ref, watch, type ComputedRef } from "vue";

import { t } from "@/i18n";
import type { URLInstallStatus } from "@/components/library/URLInstallModal.vue";
import { withBatchProgress } from "@/lib/batch-progress";
import { confirmAction } from "@/lib/confirm";
import { isSecureRemoteURL } from "@/lib/url";
import type { Skill } from "@/lib/types";
import { openPath, pickArchive, serviceErrorText } from "@/services/vault";
import type { useUiStore } from "@/stores/ui";
import type { useVault } from "@/stores/vault";

export interface LibraryActionsOptions {
  ui: ReturnType<typeof useUiStore>;
  vault: ReturnType<typeof useVault>;
  checkedSkills: ComputedRef<Skill[]>;
  checkedCount: ComputedRef<number>;
  detectedAgents: ComputedRef<number>;
  /** useLibraryFilters 的统计，用于刷新后的结果提示。 */
  nAll: ComputedRef<number>;
  nUpdate: ComputedRef<number>;
  /** useMarketUpdates 的检查入口：刷新后顺带查一次市场新版。 */
  checkSkillUpdates: (refreshMarket?: boolean) => Promise<void>;
}

export function useLibraryActions({
  ui,
  vault,
  checkedSkills,
  checkedCount,
  detectedAgents,
  nAll,
  nUpdate,
  checkSkillUpdates,
}: LibraryActionsOptions) {
  const refreshing = ref(false);
  /** 健康检查面板：打开时才请求后端。 */
  const healthOpen = ref(false);

  const urlInstallOpen = ref(false);
  const urlInput = ref("");
  const urlInstalling = ref(false);
  const urlStatus = ref<URLInstallStatus | null>(null);
  const urlInstallTitle = computed(() =>
    urlInstalling.value
      ? t("library.installing_skill")
      : urlStatus.value?.kind === "error"
        ? t("library.the_last_installation_failed_click_to_view_the_reason")
        : t("library.install_from_the_skill_website"),
  );

  watch(urlInput, () => {
    if (urlStatus.value?.kind === "error") urlStatus.value = null;
  });

  /** 收藏切换：卡片、列表和收藏页签共用。 */
  const toggleFavorite = async (s: Skill) => {
    const next = !s.favorite;
    const ok = await vault.setSkillFavorite(s.id, next);
    if (!ok) {
      ui.toast(t("library.action_failed", { error: serviceErrorText(t("library.could_not_save_the_favorite_state")) }), "warn");
      return;
    }
    ui.toast(next ? t("library.favorited", { name: s.name }) : t("library.unfavorited", { name: s.name }), next ? "ok" : "info");
  };

  const toggleSkill = async (s: Skill) => {
    if (s.enabled) {
      const ok = await confirmAction(
        t("library.disable_confirm", { name: s.name }),
        { title: t("library.deactivate_skills"), confirmText: t("library.deactivate"), tone: "danger" },
      );
      if (!ok) return;
    }
    const next = !s.enabled;
    const saved = await vault.saveSkillEnabled(s.id, next);
    if (!saved) {
      ui.toast(t("library.action_failed", { error: serviceErrorText(t("library.unable_to_save_skill_status")) }), "warn");
      return;
    }
    ui.toast(next ? t("library.enabled_named", { name: s.name }) : t("library.disabled_named", { name: s.name }), next ? "ok" : "info");
  };

  const deleteSkillFromVault = async (s: Skill) => {
    if (!(await confirmAction(t("library.delete_confirm", { name: s.name }), {
      title: t("library.delete_skill"),
      confirmText: t("library.delete"),
      tone: "danger",
    }))) return;
    const result = await vault.deleteSkill(s.id);
    if (!result) {
      ui.toast(t("library.action_failed", { error: serviceErrorText(t("library.backend_is_unavailable")) }), "warn");
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(t("library.action_failed", { error: errors[0]?.message ?? t("library.skills_are_still_occupied") }), "warn");
      return;
    }
    // 删技能会连带清掉各 Agent 里指向它的快捷方式，用信息提示列出清单。
    const removedLinks = result.removedLinks ?? [];
    if (removedLinks.length) {
      ui.toast(t("library.delete_done_with_links", {
        name: s.name,
        count: removedLinks.length,
        targets: removedLinks.join("、"),
      }), "info");
      return;
    }
    ui.toast(t("library.deleted_named", { name: s.name }), "ok");
  };

  const openRepo = async () => {
    const opened = await openPath("skills");
    ui.toast(opened ? t("library.the_skills_directory_has_been_opened_in_the_resource_manager") : t("library.unable_to_open_skill_directory"), opened ? "ok" : "warn");
  };

  const exportSelected = async () => {
    if (!checkedCount.value) {
      ui.toast(t("library.select_the_skills_to_be_exported_first"), "warn");
      return;
    }
    const result = await withBatchProgress(
      t("library.export_selected_skills"),
      () => vault.exportSkills({ skillIds: checkedSkills.value.map((s) => s.id) }),
      0,
      t("library.packaging_skills"),
    );
    if (!result) {
      ui.toast(t("library.browser_preview_cannot_export_skills_please_use_the_desktop_vers"), "info");
      return;
    }
    if (result.canceled) return;
    ui.toast(t("library.exported", { count: checkedSkills.value.length, path: result.path ?? "" }), "ok");
  };

  const openURLInstall = () => {
    urlInstallOpen.value = true;
  };

  const installFromURL = async () => {
    const url = urlInput.value.trim();
    if (!url || urlInstalling.value) return;
    if (!isSecureRemoteURL(url)) {
      urlStatus.value = { kind: "error", text: t("library.please_enter_the_skill_url_starting_with_https") };
      return;
    }
    urlInstalling.value = true;
    urlStatus.value = null;
    try {
      const result = await vault.installMarket({
        url,
        slug: "",
        name: "",
        version: "",
        sourceUrl: url,
        update: false,
      });
      if (!result) {
        urlStatus.value = {
          kind: "error",
          text: serviceErrorText(t("library.installation_failed_please_check_the_url_network_or_logs")),
        };
        return;
      }
      urlStatus.value = {
        kind: "success",
        text: t("library.installed_notice", { name: result.name || result.slug }),
      };
    } finally {
      urlInstalling.value = false;
    }
  };

  const importSkills = async () => {
    const path = await pickArchive();
    if (path === null) {
      ui.toast(t("library.the_browser_preview_cannot_open_the_local_file_selector"), "info");
      return;
    }
    if (!path) return;
    const result = await vault.importArchive(path);
    if (!result) {
      ui.toast(t("library.import_failed", { error: serviceErrorText(t("library.the_compressed_package_is_invalid_the_skill_already_exists_or_th")) }), "warn");
      return;
    }
    ui.toast(t("library.added_to_vault", { slug: result.slug, files: result.files }), "ok");
  };

  const refresh = async () => {
    if (refreshing.value) return;
    refreshing.value = true;
    try {
      await vault.refreshFromBackend(true);
      await checkSkillUpdates(true);
      ui.toast(
        t("library.scan_done_toast", { agents: detectedAgents.value, skills: nAll.value, updates: nUpdate.value ? t("library.updates_count", { count: nUpdate.value }) : t("library.already_up_to_date") }),
      );
    } finally {
      refreshing.value = false;
    }
  };

  return {
    refreshing,
    healthOpen,
    urlInstallOpen,
    urlInput,
    urlInstalling,
    urlStatus,
    urlInstallTitle,
    openURLInstall,
    installFromURL,
    importSkills,
    refresh,
    openRepo,
    exportSelected,
    toggleFavorite,
    toggleSkill,
    deleteSkillFromVault,
  };
}
