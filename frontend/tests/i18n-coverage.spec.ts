/**
 * 英文语言包覆盖率回归。
 *
 * 静态审计脚本只能看到字面量；这里守护的是「词典本身的完整性」：
 * 每个键都必须是中文、每个值都必须有英文，且值里不能再残留中文。
 * 否则会出现「中文界面正常、英文界面漏译」的隐性缺陷。
 */
import { describe, expect, it } from "vitest";

import dict from "@/lib/i18n-en.json";

const entries = Object.entries(dict as Record<string, string>);
const hasChinese = (s: string) => /[\u4e00-\u9fa5]/.test(s);

describe("english dictionary", () => {
  it("has a substantial number of entries", () => {
    expect(entries.length).toBeGreaterThan(1200);
  });

  it("never leaves Chinese in the translated value", () => {
    const leaked = entries.filter(([, v]) => hasChinese(v)).map(([k, v]) => `${k} => ${v}`);
    expect(leaked).toEqual([]);
  });

  it("has no empty translations", () => {
    const empty = entries.filter(([, v]) => v.trim() === "").map(([k]) => k);
    expect(empty).toEqual([]);
  });

  it("keeps keys and values distinct where they should differ", () => {
    // 品牌名等可以有相同值，但数量应该很少；大量相同说明漏翻。
    const identical = entries.filter(([k, v]) => k === v);
    expect(identical.length).toBeLessThan(entries.length * 0.05);
  });

  it("covers the theme names", () => {
    for (const name of ["机甲冷灰", "商务蓝", "薄荷绿", "阿里橙", "葡萄紫", "中国红", "水墨黑", "青花瓷"]) {
      expect(dict[name as keyof typeof dict]).toBeTruthy();
    }
  });

  it("covers the settings sections", () => {
    for (const name of ["通用设置", "外观设置", "市场源设置", "分发策略设置", "数据与备份设置", "关于设置"]) {
      expect(dict[name as keyof typeof dict]).toBeTruthy();
    }
  });

  it("covers the tips tab and preview wording", () => {
    for (const name of ["技巧", "我的", "加入我的", "复制提示词", "预览图", "关闭预览图（Esc）"]) {
      expect(dict[name as keyof typeof dict]).toBeTruthy();
    }
  });
});
