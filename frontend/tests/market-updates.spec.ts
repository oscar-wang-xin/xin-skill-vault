import { beforeEach, describe, expect, it, vi } from "vitest";

const checkMarketUpdates = vi.fn();
vi.mock("@/services/vault", () => ({
  checkMarketUpdates: (...args: unknown[]) => checkMarketUpdates(...args),
}));

const { loadMarketUpdates, updateCommitLabel } = await import("@/lib/market-updates");
import type { Skill } from "@/lib/types";
import type { MarketUpdate } from "@/lib/market-updates";
import { t } from "@/i18n";

function skill(over: Partial<Skill> = {}): Skill {
  return {
    id: "sk_1",
    slug: "a",
    name: "a",
    sourceRepo: "owner/repo",
    sourcePath: "skills/a",
    sourceCommit: "oldsha",
    ...over,
  } as Skill;
}

describe("loadMarketUpdates（上游提交比对）", () => {
  beforeEach(() => checkMarketUpdates.mockReset());

  it("只检查带 sourceRepo + sourceCommit 的技能", async () => {
    checkMarketUpdates.mockResolvedValue([]);
    await loadMarketUpdates([
      skill(),
      skill({ slug: "b", sourceRepo: undefined }),
      skill({ slug: "c", sourceCommit: undefined }),
    ]);
    expect(checkMarketUpdates).toHaveBeenCalledTimes(1);
    expect(checkMarketUpdates.mock.calls[0][0]).toEqual([
      { slug: "a", repo: "owner/repo", path: "skills/a", commit: "oldsha" },
    ]);
  });

  it("只返回 hasUpdate 的条目，并给出可直接用来更新的市场条目", async () => {
    checkMarketUpdates.mockResolvedValue([
      {
        slug: "a",
        repo: "owner/repo",
        commit: "abcdef1234567",
        date: "2026-12-20T00:00:00Z",
        message: "fix: newer",
        hasUpdate: true,
        url: "https://github.com/owner/repo/compare/old...new",
      },
      { slug: "a", repo: "owner/repo", commit: "oldsha", hasUpdate: false },
    ]);
    const out = await loadMarketUpdates([skill()]);
    expect(out).toHaveLength(1);
    expect(out[0].commit).toBe("abcdef1234567");
    expect(out[0].item.repo).toBe("owner/repo");
    expect(out[0].item.slug).toBe("a");
    // 更新时按记录的仓库路径定位（这里 skills/a）；缺省时按仓库根。
    expect(out[0].item.path).toBe("skills/a");
    expect(updateCommitLabel(out[0])).toBe("abcdef1 · 2026-12-20");
  });

  it("整仓安装（没有 sourcePath）的更新条目把 path 记为仓库根", async () => {
    checkMarketUpdates.mockResolvedValue([
      { slug: "a", repo: "owner/repo", commit: "abcdef1234567", hasUpdate: true },
    ]);
    const out = await loadMarketUpdates([skill({ sourcePath: undefined })]);
    expect(out).toHaveLength(1);
    expect(out[0].item.path).toBe("");
  });

  it("force 透传给后端；没有可检查的技能时不发请求", async () => {
    checkMarketUpdates.mockResolvedValue(null);
    await loadMarketUpdates([skill()], true);
    expect(checkMarketUpdates).toHaveBeenCalledWith([expect.objectContaining({ slug: "a" })], true);

    checkMarketUpdates.mockClear();
    await loadMarketUpdates([skill({ sourceRepo: undefined })]);
    expect(checkMarketUpdates).not.toHaveBeenCalled();
  });
});

describe("updateCommitLabel（空值兜底）", () => {
  const entry = (over: Partial<MarketUpdate> = {}): MarketUpdate => ({
    item: { id: "skill:a", name: "a", desc: "", author: "" },
    skill: skill(),
    ...over,
  });

  it("短 SHA 与日期齐全时按原格式显示", () => {
    expect(updateCommitLabel(entry({ commit: "abcdef1234567", date: "2026-12-20T00:00:00Z" })))
      .toBe("abcdef1 · 2026-12-20");
  });

  it("只有日期或只有 SHA 时只显示可用部分", () => {
    expect(updateCommitLabel(entry({ date: "2026-12-20T00:00:00Z" }))).toBe("2026-12-20");
    expect(updateCommitLabel(entry({ commit: "abcdef1234567" }))).toBe("abcdef1");
  });

  it("commit 与 date 全空时回落到「有更新」，不返回空串", () => {
    const label = updateCommitLabel(entry({ message: "fix: newer" }));
    expect(label).toBe(t("library.has_update"));
    expect(label.length).toBeGreaterThan(0);
  });

  it("支持自定义兜底文案，供不带提交信息的 toast 使用", () => {
    expect(updateCommitLabel(entry(), "")).toBe("");
    expect(updateCommitLabel(entry(), "N/A")).toBe("N/A");
  });
});
