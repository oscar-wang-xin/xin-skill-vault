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
import { promptLabSamples } from "@/lib/promptlab-samples";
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
    // 参数名不是 count 的计数文案（{agents}/{skills}、{diffs}）也要单数化
    expect(t("agents.page_summary", { agents: 1, skills: 3 })).toBe(
      "1 Agent · 3 skills · pick an Agent on the left and manage its directory on the right",
    );
    expect(t("library.scan_finished", { diffs: 1, same: 2, extra: "" })).toBe("Scan complete: 1 difference · 2 in sync");
    // 原先 SINGULAR 表里缺的词
    expect(t("sessions.page_summary", { count: 1, size: "2 KB" })).toBe("1 session · 2 KB");
    expect(t("promptlab.chars", { count: 1 })).toBe("1 character");
    expect(t("prompts.tips_count", { count: 1 })).toBe("1 tip");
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

  const walkSrc = (dir: string): string[] =>
    fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
      const full = path.join(dir, entry.name);
      return entry.isDirectory() ? walkSrc(full) : [full];
    });

  it("only references keys that exist", () => {
    // 扫整个 src（不再维护手工文件清单）：新增页面 / 组件自动纳入。
    const srcRoot = path.resolve("src");
    const files = walkSrc(srcRoot).filter(
      (file) =>
        /\.(vue|ts)$/.test(file) &&
        !path.basename(file).startsWith("messages") &&
        !file.endsWith(".d.ts"),
    );
    const missing: string[] = [];
    for (const file of files) {
      const source = fs.readFileSync(file, "utf8");
      const rel = path.relative(srcRoot, file);
      for (const match of source.matchAll(/(?<![\w$])\$?t\(\s*["']([^"']+)["']/g)) {
        const key = match[1];
        if (!(key in messages)) missing.push(`${rel}: ${key}`);
      }
      // 路由元数据的 titleKey / groupKey 不是 t(...) 调用，单独扫。
      for (const match of source.matchAll(/(?:titleKey|groupKey):\s*["']([^"']+)["']/g)) {
        const key = match[1];
        if (!(key in messages)) missing.push(`${rel}: ${key}`);
      }
    }
    expect(missing).toEqual([]);
  });

  it("covers the dynamic prompt lab keys", () => {
    // PromptLabView 用模板字符串拼 key（rule / dim / topic / sample），静态匹配抓不到。
    const ruleSource = fs.readFileSync(path.resolve("../internal/promptlab/review.go"), "utf8");
    const rules = Array.from(ruleSource.matchAll(/rule[A-Z]\d+\s*=\s*"([A-Z]\d+)"/g)).map((m) => m[1]);
    expect(rules.length).toBeGreaterThan(0);

    const missing: string[] = [];
    for (const rule of rules) {
      for (const field of ["title", "why"]) {
        if (!(`promptlab.rule.${rule}.${field}` in messages)) missing.push(`promptlab.rule.${rule}.${field}`);
      }
    }
    for (const dim of ["task", "output", "constraint", "context", "precision", "structure"]) {
      if (!(`promptlab.dim.${dim}` in messages)) missing.push(`promptlab.dim.${dim}`);
    }
    for (const topic of [
      "task",
      "structure",
      "output",
      "role",
      "fallback",
      "constraint",
      "precision",
      "concision",
      "input",
      "example",
      "variable",
    ]) {
      if (!(`promptlab.topic.${topic}` in messages)) missing.push(`promptlab.topic.${topic}`);
    }
    for (const sample of promptLabSamples("zh")) {
      if (!(`promptlab.sample_${sample.id}` in messages)) missing.push(`promptlab.sample_${sample.id}`);
    }
    expect(missing).toEqual([]);
  });

  it("keeps Chinese out of English values", () => {
    const cjk = /[\u4e00-\u9fff]/;
    // H03 的 why 在举「中英文混用」的例子，原文含「请」，属有意保留。
    const allowed = new Set(["promptlab.rule.H03.why"]);
    const offenders = Object.entries(messages)
      .filter(([key, value]) => !allowed.has(key) && cjk.test(value.en))
      .map(([key, value]) => `${key}: ${value.en}`);
    expect(offenders).toEqual([]);
  });
});
