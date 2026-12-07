/**
 * Key-based 文案的完整性：
 * - 每条都有中英文；
 * - 变量能被替换；
 * - 已迁移文件里引用的 key 都存在于目录。
 */
import fs from "node:fs";
import path from "node:path";

import { describe, expect, it } from "vitest";

import { t } from "@/i18n";
import { messages } from "@/i18n/messages";
import { confirmAction, confirmState, resolveConfirm } from "@/lib/confirm";
import { locale } from "@/lib/i18n";

describe("i18n messages", () => {
  it("has both languages for every key", () => {
    for (const [key, value] of Object.entries(messages)) {
      expect(value.zh, key).toBeTruthy();
      expect(value.en, key).toBeTruthy();
    }
  });

  it("has no duplicate keys across module files", () => {
    const dir = path.resolve("src/i18n");
    const files = fs.readdirSync(dir).filter((name) => name.startsWith("messages.") && name.endsWith(".ts"));
    const seen = new Map<string, string>();
    const duplicates: string[] = [];
    for (const file of files) {
      const source = fs.readFileSync(path.join(dir, file), "utf8");
      for (const match of source.matchAll(/"([^"]+)":\s*\{/g)) {
        const key = match[1];
        if (seen.has(key)) duplicates.push(`${key} (${seen.get(key)} + ${file})`);
        else seen.set(key, file);
      }
    }
    expect(duplicates).toEqual([]);
  });

  it("uses singular nouns for a count of one", () => {
    const previous = locale.value;
    locale.value = "en";
    expect(t("agents.skill_count", { count: 1 })).toBe("1 skill");
    expect(t("agents.skill_count", { count: 2 })).toBe("2 skills");
    expect(t("agents.scan_detected", { count: 1, names: "A", more: "" })).toBe("Scan complete: 1 Agent detected: A");
    locale.value = previous;
  });

  it("interpolates params and follows locale", () => {
    const previous = locale.value;
    locale.value = "zh";
    expect(t("settings.saved_theme", { name: "石墨" })).toBe("已保存 · 主题：石墨");
    locale.value = "en";
    expect(t("settings.saved_theme", { name: "Graphite" })).toBe("Saved · Theme: Graphite");
    locale.value = previous;
  });

  it("localizes dialog defaults at call time", async () => {
    const previous = locale.value;
    locale.value = "zh";
    const zh = confirmAction("message");
    expect(confirmState.value?.title).toBe("确认操作");
    expect(confirmState.value?.confirmText).toBe("确定");
    resolveConfirm(false);
    await zh;

    locale.value = "en";
    const en = confirmAction("message");
    expect(confirmState.value?.title).toBe("Confirm");
    expect(confirmState.value?.cancelText).toBe("Cancel");
    resolveConfirm(false);
    await en;
    locale.value = previous;
  });

  it("only references keys that exist", () => {
    const dir = path.resolve("src/components/settings");
    const files = [
      path.resolve("src/App.vue"),
      path.resolve("src/router/index.ts"),
      path.resolve("src/views/SettingsView.vue"),
      path.resolve("src/views/OverviewView.vue"),
      path.resolve("src/views/ProjectsView.vue"),
      path.resolve("src/views/PromptsView.vue"),
      path.resolve("src/views/LibraryView.vue"),
      path.resolve("src/views/AgentsView.vue"),
      path.resolve("src/views/MarketView.vue"),
      path.resolve("src/components/MarketSources.vue"),
      path.resolve("src/components/FeedToolbar.vue"),
      path.resolve("src/components/SkillDrawer.vue"),
      path.resolve("src/components/DistributeModal.vue"),
      path.resolve("src/components/CompareModal.vue"),
      path.resolve("src/components/TrashManager.vue"),
      path.resolve("src/components/UpdateModal.vue"),
      path.resolve("src/components/CategoryTabs.vue"),
      path.resolve("src/components/AppTooltip.vue"),
      path.resolve("src/components/CardGridSkeleton.vue"),
      path.resolve("src/components/ViewSkeleton.vue"),
      path.resolve("src/views/TrashView.vue"),
      path.resolve("src/views/NotFoundView.vue"),
      path.resolve("src/components/prompts/PromptTips.vue"),
      path.resolve("src/components/prompts/PromptTipModal.vue"),
      path.resolve("src/components/prompts/PromptTipPreview.vue"),
      path.resolve("src/components/projects/ProjectSkillSyncModal.vue"),
      path.resolve("src/components/projects/ProjectSyncReportModal.vue"),
      path.resolve("src/components/FlowStage.vue"),
      path.resolve("src/components/AgentDirsPanel.vue"),
      path.resolve("src/components/ConfirmDialog.vue"),
      path.resolve("src/components/PromptDialog.vue"),
      path.resolve("src/components/ChoiceDialog.vue"),
      path.resolve("src/components/CommandPalette.vue"),
      path.resolve("src/components/BatchProgressModal.vue"),
      path.resolve("src/components/UpdateNotice.vue"),
      path.resolve("src/lib/confirm.ts"),
      path.resolve("src/lib/prompt.ts"),
      path.resolve("src/lib/choice.ts"),
      path.resolve("src/lib/library-filters.ts"),
      path.resolve("src/lib/skill-view.ts"),
      path.resolve("src/lib/feed-sort.ts"),
      path.resolve("src/lib/agent-entry-list.ts"),
      path.resolve("src/lib/batch-progress.ts"),
      path.resolve("src/stores/vault-support.ts"),
      path.resolve("src/stores/updates.ts"),
      path.resolve("src/stores/vault-projects.ts"),
      path.resolve("src/services/vault.ts"),
      ...fs.readdirSync(dir).filter((name) => name.endsWith(".vue")).map((name) => path.join(dir, name)),
      ...fs.readdirSync(path.resolve("src/components/library")).filter((name) => name.endsWith(".vue")).map((name) => path.resolve("src/components/library", name)),
      ...fs.readdirSync(path.resolve("src/components/agents")).filter((name) => name.endsWith(".vue")).map((name) => path.resolve("src/components/agents", name)),
      ...fs.readdirSync(path.resolve("src/components/market")).filter((name) => name.endsWith(".vue")).map((name) => path.resolve("src/components/market", name)),
    ];
    const missing: string[] = [];
    for (const file of files) {
      const source = fs.readFileSync(file, "utf8");
      for (const match of source.matchAll(/(?<![\w$])\$?t\(\s*["']([^"']+)["']/g)) {
        const key = match[1];
        if (!(key in messages)) missing.push(`${path.basename(file)}: ${key}`);
      }
    }
    expect(missing).toEqual([]);
  });
});