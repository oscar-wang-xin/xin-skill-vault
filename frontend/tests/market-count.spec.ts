/**
 * 侧栏「资源」徽标的市场技能总数。
 *
 * 守住三点：写入会持久化、非法值归零、0 也能写回（移除全部市场源后要清零）。
 */
import { beforeEach, describe, expect, it } from "vitest";

import { marketSkillCount, setMarketSkillCount } from "@/lib/market-count";

describe("market skill count", () => {
  beforeEach(() => {
    localStorage.clear();
    setMarketSkillCount(0);
  });

  it("stores the total for the next launch", () => {
    setMarketSkillCount(742);
    expect(marketSkillCount.value).toBe(742);
    expect(localStorage.getItem("xsv2-market-count-v1")).toBe("742");
  });

  it("floors decimals and clamps invalid input to zero", () => {
    setMarketSkillCount(12.8);
    expect(marketSkillCount.value).toBe(12);
    setMarketSkillCount(Number.NaN);
    expect(marketSkillCount.value).toBe(0);
    setMarketSkillCount(-5);
    expect(marketSkillCount.value).toBe(0);
  });

  it("can clear a previous value", () => {
    setMarketSkillCount(88);
    setMarketSkillCount(0);
    expect(marketSkillCount.value).toBe(0);
    expect(localStorage.getItem("xsv2-market-count-v1")).toBe("0");
  });
});