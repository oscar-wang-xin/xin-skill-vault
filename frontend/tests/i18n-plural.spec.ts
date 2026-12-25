/**
 * 英文单复数机制：
 * - enOne 显式单复数（含动词、代词与整句语法）；
 * - 未提供 enOne 时，singularize 支持「1 + 形容词 + 复数名词」；
 * - count=0/1/2 在中英两种语言下输出均正确。
 */
import { describe, expect, it } from "vitest";

import { t } from "@/i18n";
import { messages } from "@/i18n/messages";
import { locale } from "@/lib/i18n";

const interpolate = (s: string, p: Record<string, string | number>) =>
  Object.entries(p).reduce((acc, [k, v]) => acc.split(`{${k}}`).join(String(v)), s);

const cases: Array<{
  key: keyof typeof messages;
  params: (n: number) => Record<string, string | number>;
  en: [string, string, string];
}> = [
  {
    key: "app.updatable_skills_tip",
    params: (count) => ({ count }),
    en: ["0 skills have updates", "1 skill has an update", "2 skills have updates"],
  },
  {
    key: "agents.scan_errors",
    params: (count) => ({ count }),
    en: [
      "0 skill directories could not be read",
      "1 skill directory could not be read",
      "2 skill directories could not be read",
    ],
  },
  {
    key: "agents.batch_delete_confirm",
    params: (count) => ({ count, agent: "Claude" }),
    en: [
      "Delete 0 selected skill entries from Claude. Links remove only the link; copies remove only this Agent's copy. The vault source is untouched.",
      "Delete 1 selected skill entry from Claude. The link removes only the link; a copy removes only this Agent's copy. The vault source is untouched.",
      "Delete 2 selected skill entries from Claude. Links remove only the link; copies remove only this Agent's copy. The vault source is untouched.",
    ],
  },
  {
    key: "agents.delete_copy_done",
    params: (count) => ({ count, name: "foo", targets: "A" }),
    en: [
      "Deleted foo and removed 0 linked shortcuts: A",
      "Deleted foo and removed 1 linked shortcut: A",
      "Deleted foo and removed 2 linked shortcuts: A",
    ],
  },
  {
    key: "agents.all_selected",
    params: (count) => ({ count, agent: "Claude" }),
    en: ["Selected all 0 skills in Claude", "Selected 1 skill in Claude", "Selected all 2 skills in Claude"],
  },
  {
    key: "agents.scan_detected",
    params: (count) => ({ count, names: "A", more: "" }),
    en: [
      "Scan complete: 0 Agents detected: A",
      "Scan complete: 1 Agent detected: A",
      "Scan complete: 2 Agents detected: A",
    ],
  },
  {
    key: "library.apply_group_default",
    params: (count) => ({ count }),
    en: [
      "Apply the group to 0 default Agents",
      "Apply the group to 1 default Agent",
      "Apply the group to 2 default Agents",
    ],
  },
  {
    key: "library.distribute_group",
    params: (count) => ({ count }),
    en: [
      "Distribute 0 group skills to Agents, projects, or directories",
      "Distribute 1 group skill to Agents, projects, or directories",
      "Distribute 2 group skills to Agents, projects, or directories",
    ],
  },
  {
    key: "library.delete_done_with_links",
    params: (count) => ({ count, name: "foo", targets: "A" }),
    en: [
      "Deleted foo and removed 0 linked shortcuts: A",
      "Deleted foo and removed 1 linked shortcut: A",
      "Deleted foo and removed 2 linked shortcuts: A",
    ],
  },
  {
    key: "library.batch_disable_confirm",
    params: (count) => ({ count }),
    en: [
      "Disable 0 selected skills? Their directories move to .disabled/ and distributions are removed.",
      "Disable 1 selected skill? Its directory moves to .disabled/ and distributions are removed.",
      "Disable 2 selected skills? Their directories move to .disabled/ and distributions are removed.",
    ],
  },
  {
    key: "library.batch_delete_confirm",
    params: (count) => ({ count }),
    en: [
      "Delete 0 selected skills? They move to the trash and all distributions are removed.",
      "Delete 1 selected skill? It moves to the trash and all distributions are removed.",
      "Delete 2 selected skills? They move to the trash and all distributions are removed.",
    ],
  },
  {
    key: "library.set_tags_message",
    params: (count) => ({ count }),
    en: ["Set tags for 0 selected skills", "Set tags for 1 selected skill", "Set tags for 2 selected skills"],
  },
  {
    key: "library.restored_ignored",
    params: (count) => ({ count }),
    en: ["Restored 0 ignored records", "Restored 1 ignored record", "Restored 2 ignored records"],
  },
  {
    key: "market.update_confirm",
    params: (count) => ({ count }),
    en: [
      "Update 0 installed skills? Each old version goes to the trash first.",
      "Update 1 installed skill? Its old version goes to the trash first.",
      "Update 2 installed skills? Each old version goes to the trash first.",
    ],
  },
  {
    key: "prompts.batch_desc",
    params: (count) => ({ count }),
    en: [
      "0 prompts selected. Only category and tags are changed; bodies stay untouched.",
      "1 prompt selected. Only its category and tags are changed; its body stays untouched.",
      "2 prompts selected. Only category and tags are changed; bodies stay untouched.",
    ],
  },
  {
    key: "settings.backup_saved_cleaned",
    params: (count) => ({ count }),
    en: [
      "Backup saved; 0 old archives removed",
      "Backup saved; 1 old archive removed",
      "Backup saved; 2 old archives removed",
    ],
  },
  {
    key: "ui.overwrite_prefix",
    params: (count) => ({ count }),
    en: [
      "0 skill × Agent pairs are already distributed.\\n\\n",
      "1 skill × Agent pair is already distributed.\\n\\n",
      "2 skill × Agent pairs are already distributed.\\n\\n",
    ],
  },
  {
    key: "ui.fallback_suffix",
    params: (count) => ({ count }),
    en: [", 0 links failed and were copied", ", 1 link failed and was copied", ", 2 links failed and were copied"],
  },
  {
    key: "ui.purge_batch_confirm",
    params: (count) => ({ count }),
    en: [
      "Permanently delete 0 selected items?\\n\\nThis removes them from disk and cannot be undone.",
      "Permanently delete 1 selected item?\\n\\nThis removes it from disk and cannot be undone.",
      "Permanently delete 2 selected items?\\n\\nThis removes them from disk and cannot be undone.",
    ],
  },
  // 多个数值参数：任一计数为 1 时兜底单数化只改对应名词，不影响另一个参数
  {
    key: "market.loaded",
    params: (items) => ({ items, sources: 1 }),
    en: [
      "Loaded 0 skills from 1 market source",
      "Loaded 1 skill from 1 market source",
      "Loaded 2 skills from 1 market source",
    ],
  },
  {
    key: "ui.distributed_agents",
    params: (count) => ({ count, agents: 1, mode: "link", skipped: "", fallback: "" }),
    en: [
      "Wrote 0 skills to 1 Agent directory using link",
      "Wrote 1 skill to 1 Agent directory using link",
      "Wrote 2 skills to 1 Agent directory using link",
    ],
  },
  {
    key: "health.summary",
    params: (n) => ({ error: n, warn: n }),
    en: ["0 errors · 0 warnings", "1 error · 1 warning", "2 errors · 2 warnings"],
  },
];

describe("i18n singular/plural", () => {
  it("selects plural for 0/2 and singular for 1 via Intl.PluralRules", () => {
    const rules = new Intl.PluralRules("en");
    expect(rules.select(0)).toBe("other");
    expect(rules.select(1)).toBe("one");
    expect(rules.select(2)).toBe("other");
  });

  it("renders count=0/1/2 correctly in English and Chinese", () => {
    const previous = locale.value;
    for (const c of cases) {
      locale.value = "en";
      for (const [i, n] of [0, 1, 2].entries()) {
        expect(t(c.key, c.params(n)), `${c.key} en count=${n}`).toBe(c.en[i]);
      }
      locale.value = "zh";
      for (const n of [0, 1, 2]) {
        expect(t(c.key, c.params(n)), `${c.key} zh count=${n}`).toBe(
          interpolate(messages[c.key].zh, c.params(n)),
        );
      }
    }
    locale.value = previous;
  });

  it("keeps enOne free of Chinese and unreplaced count placeholders", () => {
    for (const [key, value] of Object.entries(messages)) {
      if (value.enOne === undefined) continue;
      expect(value.enOne, `${key}.enOne`).not.toMatch(/[\u4e00-\u9fff]/);
      expect(value.enOne, `${key}.enOne`).not.toContain("{count}");
    }
  });
});
