import { describe, expect, it } from "vitest";

import { folderName } from "@/lib/library-filters";
import { skillName } from "@/lib/skill-view";
import type { Skill } from "@/lib/types";

const makeSkill = (patch: Partial<Skill>): Skill =>
  ({
    id: "sk_demo",
    slug: "demo",
    name: "demo",
    desc: "",
    version: "1.0.0",
    ...patch,
  }) as Skill;

describe("skill list naming", () => {
  it("uses the directory name as the primary title", () => {
    expect(folderName(makeSkill({ slug: "archify", name: "archify" }))).toBe("archify");
    expect(folderName(makeSkill({ slug: "archify4workbuddy__skillhub", name: "archify" }))).toBe(
      "archify4workbuddy__skillhub",
    );
  });

  it("falls back to the directory when SKILL.md has no name", () => {
    expect(skillName(makeSkill({ slug: "fallback", name: "" }))).toBe("fallback");
  });

  it("keeps same-named skills distinguishable by their directory", () => {
    const a = makeSkill({ id: "sk_a", slug: "archify", name: "archify" });
    const b = makeSkill({ id: "sk_b", slug: "archify4workbuddy__skillhub", name: "archify" });
    expect(folderName(a)).not.toBe(folderName(b));
    expect(skillName(a)).toBe("archify");
    expect(skillName(b)).toBe("archify");
  });
});
