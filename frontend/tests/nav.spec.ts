/**
 * 侧栏导航模型。
 *
 * 路由的中文 `title` 兜底字段可以省略，导航必须只依赖 `titleKey`；
 * 这条回归守住「去掉 title 后侧栏整块消失」的问题。
 */
import { describe, expect, it } from "vitest";

import { buildNavGroups, buildNavItems } from "@/lib/nav";
import { routes } from "@/router";

describe("navigation model", () => {
  it("includes every non-hidden route", () => {
    const items = buildNavItems(routes);
    const paths = items.map((item) => item.path);
    for (const path of ["/overview", "/library", "/agent", "/market", "/projects", "/prompts", "/settings", "/trash"]) {
      expect(paths, path).toContain(path);
    }
    expect(items.length).toBeGreaterThanOrEqual(8);
  });

  it("builds non-empty groups and keeps every item", () => {
    const items = buildNavItems(routes);
    const groups = buildNavGroups(routes);
    expect(groups.length).toBeGreaterThanOrEqual(2);
    expect(groups.flatMap((group) => group.items)).toHaveLength(items.length);
    for (const group of groups) expect(group.items.length).toBeGreaterThan(0);
  });

  it("only uses keys and leaves the fallback route out", () => {
    for (const item of buildNavItems(routes)) {
      expect(item.titleKey).toMatch(/^app\.nav_/);
      expect(item.path).not.toBe("/:pathMatch(.*)*");
    }
  });
});