/**
 * 技能库搜索的大小写规则：描述 / 标签 / 目录名都要按小写比较。
 */
import { effectScope, ref } from "vue";
import { describe, expect, it } from "vitest";

import { useLibraryFilters, type LibTab } from "@/lib/library-filters";
import type { Skill } from "@/lib/types";

const makeSkill = (patch: Partial<Skill> & { id: string; slug: string }): Skill =>
  ({
    name: patch.slug,
    desc: "",
    tags: [],
    source: "scan",
    agents: [],
    enabled: true,
    favorite: false,
    updatedAt: 0,
    ...patch,
  }) as Skill;

const skills: Skill[] = [
  makeSkill({ id: "1", slug: "pdf-kit", name: "PDF Toolkit", desc: "把 PDF 转成 Markdown", tags: ["Official"] }),
  makeSkill({ id: "2", slug: "Writer", name: "Writer", desc: "写周报用", tags: ["AI"] }),
  makeSkill({ id: "3", slug: "plain", name: "Plain", desc: "无关技能", tags: [] }),
];

function setup() {
  const tab = ref<LibTab>("mine");
  const scope = effectScope();
  const api = scope.run(() => useLibraryFilters({ skills: ref(skills), tab, hasUpdate: () => false }))!;
  return { api, stop: () => scope.stop() };
}

const idsFor = (query: string): string[] => {
  const { api, stop } = setup();
  api.query.value = query;
  const ids = api.visibleSkills.value.map((item) => item.id);
  stop();
  return ids;
};

describe("library search case handling", () => {
  it("finds descriptions written in upper case", () => {
    expect(idsFor("pdf 转")).toEqual(["1"]);
    expect(idsFor("PDF")).toEqual(["1"]);
  });

  it("finds tags written in upper case", () => {
    expect(idsFor("official")).toEqual(["1"]);
    // 子串匹配：plain 的名字里也含 ai，所以这里只断言命中了带 AI 标签的那条。
    expect(idsFor("ai")).toContain("2");
  });

  it("finds directory names written in upper case", () => {
    expect(idsFor("WRITER")).toEqual(["2"]);
  });

  it("still filters out skills that do not match", () => {
    expect(idsFor("zzz")).toEqual([]);
  });
});
