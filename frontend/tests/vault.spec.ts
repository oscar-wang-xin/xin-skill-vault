import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";

import type { MarketItem } from "@/lib/types";
import { useVault } from "@/stores/vault";

const item: MarketItem = {
  id: "m99",
  name: "test-skill",
  desc: "测试用技能",
  author: "qa",
  source: "skills.sh",
  installs: "1k",
  tags: ["meta"],
  icon: "🧪",
  installed: false,
  version: "1.0.0",
  latest: "1.1.0",
};

describe("vault store", () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
  });

  it("市场安装后进入技能库，且可反查", () => {
    const vault = useVault();
    vault.seedSampleData();
    const before = vault.skills.length;

    const skill = vault.installFromMarket(item, "skills.sh");

    expect(skill).not.toBeNull();
    expect(vault.skills.length).toBe(before + 1);
    expect(vault.isInstalled("test-skill")).toBe(true);
    expect(vault.skills.some((s) => s.slug === "test-skill")).toBe(true);
  });

  it("市场安装只入库，不会自动分发到任何 Agent", () => {
    const vault = useVault();
    vault.seedSampleData();
    const countBefore = vault.agents.reduce((n, a) => n + a.count, 0);

    const skill = vault.installFromMarket(item, "skills.sh")!;

    expect(skill.agents).toEqual([]);
    expect(vault.agents.reduce((n, a) => n + a.count, 0)).toBe(countBefore);
  });

  it("给不在技能库里的技能分发不会改动任何计数", () => {
    const vault = useVault();
    vault.seedSampleData();
    const countBefore = vault.agents.reduce((n, a) => n + a.count, 0);
    const agent = vault.agents.find((a) => a.detected)!;

    vault.distribute(["sk_mkt_not-installed"], [agent.id], "agent");

    expect(vault.agents.reduce((n, a) => n + a.count, 0)).toBe(countBefore);
  });

  it("重复安装不会产生第二个副本", () => {
    const vault = useVault();
    vault.installFromMarket(item, "skills.sh");
    const again = vault.installFromMarket(item, "skills.sh");

    expect(again).toBeNull();
    expect(vault.skills.filter((s) => s.slug === "test-skill")).toHaveLength(1);
  });

  it("更新技能会抬版本号，且清掉「有更新」的依据", () => {
    const vault = useVault();
    vault.installFromMarket(item, "skills.sh");

    const updated = vault.updateSkill("test-skill");
    expect(updated?.version).toBe("1.1.0");

    const skill = vault.skills.find((s) => s.slug === "test-skill")!;
    expect(skill.latest).toBe(skill.version);
  });

  it("分发会同时写回技能与 Agent 的计数", () => {
    const vault = useVault();
    vault.installFromMarket(item, "skills.sh");
    const skill = vault.skills.find((s) => s.slug === "test-skill")!;
    const agent = vault.agents.find((a) => a.detected)!;
    const before = agent.count;

    vault.distribute([skill.id], [agent.id], "agent");

    expect(skill.agents).toContain(agent.id);
    expect(agent.count).toBe(before + 1);
  });

  it("分发是幂等的：同一目标重复分发不会重复计数", () => {
    const vault = useVault();
    vault.installFromMarket(item, "skills.sh");
    const skill = vault.skills.find((s) => s.slug === "test-skill")!;
    const agent = vault.agents.find((a) => a.detected)!;

    vault.distribute([skill.id], [agent.id], "agent");
    const afterFirst = agent.count;
    vault.distribute([skill.id], [agent.id], "agent");

    expect(agent.count).toBe(afterFirst);
    expect(skill.agents.filter((id) => id === agent.id)).toHaveLength(1);
  });

  it("卸载会收回 Agent 计数与项目引用", () => {
    const vault = useVault();
    vault.installFromMarket(item, "skills.sh");
    const skill = vault.skills.find((s) => s.slug === "test-skill")!;
    const agent = vault.agents.find((a) => a.detected)!;
    const project = vault.projects[0];

    vault.distribute([skill.id], [agent.id], "agent");
    vault.distribute([skill.id], [project.id], "project");
    const before = agent.count;

    vault.removeSkills([skill.id]);

    expect(agent.count).toBe(before - 1);
    expect(project.skills).not.toContain(skill.id);
    expect(vault.skills.some((s) => s.slug === "test-skill")).toBe(false);
  });

  it("删除技能用原地删除，页面持有的数组引用不失效", () => {
    const vault = useVault();
    vault.installFromMarket(item, "skills.sh");
    const ref = vault.skills;
    const skill = vault.skills.find((s) => s.slug === "test-skill")!;

    vault.removeSkills([skill.id]);

    expect(vault.skills).toBe(ref);
    expect(vault.skills.some((s) => s.slug === "test-skill")).toBe(false);
  });
});
