import { effectScope, nextTick, ref } from "vue";
import { describe, expect, it } from "vitest";

import { PAGE_LIMIT, useLibraryFilters, type LibTab } from "@/lib/library-filters";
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
  makeSkill({
    id: "1",
    slug: "alpha",
    name: "Alpha Skill",
    desc: "管理本地技能",
    tags: ["工具"],
    source: "market",
    updatedAt: 3,
    favorite: true,
    agents: ["a"],
  }),
  makeSkill({
    id: "2",
    slug: "beta",
    name: "Beta",
    desc: "另一个技能",
    tags: ["写作"],
    source: "github",
    updatedAt: 9,
    agents: ["a", "b"],
  }),
  makeSkill({
    id: "3",
    slug: "gamma",
    name: "Gamma",
    desc: "已停用的项",
    source: "scan",
    updatedAt: 5,
    enabled: false,
  }),
];

const hasUpdate = (skill: Skill) => skill.id === "2";

function setup(initialTab: LibTab = "mine") {
  const tab = ref<LibTab>(initialTab);
  const scope = effectScope();
  const api = scope.run(() =>
    useLibraryFilters({
      skills: ref(skills),
      tab,
      hasUpdate,
    }),
  )!;
  return { tab, api, stop: () => scope.stop() };
}

describe("useLibraryFilters", () => {
  it("counts each repository filter", () => {
    const { api, stop } = setup();
    expect(api.nAll.value).toBe(3);
    expect(api.nDist.value).toBe(2);
    expect(api.nUpdate.value).toBe(1);
    expect(api.nDisabled.value).toBe(1);
    expect(api.nFavorite.value).toBe(1);
    expect(api.repoFilters.value.find((item) => item.id === "none")?.n).toBe(1);
    stop();
  });

  it("filters by repository state", () => {
    const { api, stop } = setup();
    // updatedAt 是「距今小时数」，越小越新；默认按最近更新倒序
    api.filter.value = "distributed";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["alpha", "beta"]);
    api.filter.value = "none";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["gamma"]);
    api.filter.value = "disabled";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["gamma"]);
    api.filter.value = "update";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["beta"]);
    stop();
  });

  it("matches name, slug, description and tags, ignoring case", () => {
    const { api, stop } = setup();
    api.query.value = "ALPHA";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["alpha"]);
    api.query.value = "beta";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["beta"]);
    api.query.value = "本地技能";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["alpha"]);
    api.query.value = "写作";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["beta"]);
    stop();
  });

  it("sorts by the chosen field and falls back to the folder name", () => {
    const { api, stop } = setup();
    api.sortBy.value = "name";
    api.sortDir.value = "asc";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["alpha", "beta", "gamma"]);
    api.sortDir.value = "desc";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["gamma", "beta", "alpha"]);

    api.sortBy.value = "source";
    api.sortDir.value = "asc";
    // market(0) → scan(1) → github(2)
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["alpha", "gamma", "beta"]);

    // updatedAt 是距今小时数：3 / 5 / 9，越小越新
    api.sortBy.value = "updated";
    api.sortDir.value = "desc";
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["alpha", "gamma", "beta"]);
    stop();
  });

  it("keeps the favorites tab scoped to favorites", async () => {
    const { tab, api, stop } = setup();
    tab.value = "favorites";
    await nextTick();
    expect(api.filter.value).toBe("favorite");
    expect(api.visibleSkills.value.map((item) => item.slug)).toEqual(["alpha"]);

    tab.value = "mine";
    await nextTick();
    expect(api.filter.value).toBe("all");
    stop();
  });

  it("loads more in pages and resets on filter change", () => {
    const many = Array.from({ length: PAGE_LIMIT + 5 }, (_, index) =>
      makeSkill({ id: String(index), slug: `skill-${index}`, updatedAt: index }),
    );
    const tab = ref<LibTab>("mine");
    const scope = effectScope();
    const api = scope.run(() => useLibraryFilters({ skills: ref(many), tab, hasUpdate }))!;

    expect(api.displayedSkills.value).toHaveLength(PAGE_LIMIT);
    expect(api.remainingSkills.value).toBe(5);
    api.loadMore();
    expect(api.displayedSkills.value).toHaveLength(PAGE_LIMIT + 5);

    api.query.value = "skill-1";
    expect(api.displayedSkills.value.length).toBeLessThanOrEqual(PAGE_LIMIT);
    scope.stop();
  });

  it("applyQuery returns to the vault tab with filters cleared", () => {
    const { tab, api, stop } = setup();
    tab.value = "scan";
    api.filter.value = "disabled";
    api.applyQuery("alpha");
    expect(tab.value).toBe("mine");
    expect(api.filter.value).toBe("all");
    expect(api.query.value).toBe("alpha");
    stop();
  });
});