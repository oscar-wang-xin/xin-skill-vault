import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import MarketItemRow from "@/components/market/MarketItemRow.vue";
import type { MarketItem } from "@/lib/types";

const item = {
  id: "m1",
  name: "demo",
  slug: "demo",
  desc: "说明",
  description: "说明",
  author: "acme",
  source: "skills.sh",
  tags: [],
  icon: "📦",
  installed: false,
  version: "1.0.0",
  latest: "1.0.0",
  installs: "0",
  repo: "acme/skills",
} as MarketItem;

const mountRow = (props: { inVault?: boolean; updatable?: boolean }) =>
  mount(MarketItemRow, {
    props: { item, version: "1.0.0", updatable: false, ...props },
    global: { mocks: { $t: (key: string) => key } },
  });

describe("MarketItemRow 已安装状态", () => {
  it("库里已有同 slug 技能时显示「卸载」，不再显示「安装」", () => {
    const w = mountRow({ inVault: true });
    const actions = w.findAll(".mk-action");
    expect(actions).toHaveLength(1);
    expect(actions[0].classes()).toContain("mk-action-uninstall");
    expect(actions[0].text()).toBe("market.uninstall");
  });

  it("库里没有该技能时仍是「安装」按钮", () => {
    const w = mountRow({ inVault: false });
    const actions = w.findAll(".mk-action");
    expect(actions).toHaveLength(1);
    expect(actions[0].classes()).not.toContain("mk-action-uninstall");
    expect(actions[0].text()).toBe("market.install");
  });

  it("可更新的在库条目优先显示「可更新」", () => {
    const w = mountRow({ inVault: true, updatable: true });
    const actions = w.findAll(".mk-action");
    expect(actions).toHaveLength(1);
    expect(actions[0].classes()).toContain("mk-action-update");
    expect(actions[0].text()).toBe("market.updatable");
  });
});
