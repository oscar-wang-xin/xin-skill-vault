import { describe, expect, it } from "vitest";

import { localTime } from "../src/lib/time";

describe("localTime", () => {
  it("把 UTC 时间转成本地时区", () => {
    const iso = "2026-12-12T08:00:00Z";
    const d = new Date(iso);
    const pad = (n: number) => String(n).padStart(2, "0");
    const want = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
    expect(localTime(iso)).toBe(want);
  });

  it("跨天时日期跟着时区变化", () => {
    // UTC 的 23:30 在东八区已是次日 07:30。
    const got = localTime("2026-12-12T23:30:00Z");
    const d = new Date("2026-12-12T23:30:00Z");
    expect(got.startsWith(String(d.getFullYear()))).toBe(true);
    expect(got.endsWith(`${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`)).toBe(true);
  });

  it("空值返回空串", () => {
    expect(localTime("")).toBe("");
    expect(localTime(undefined as unknown as string)).toBe("");
  });

  it("无法解析时退回原字符串的日期部分", () => {
    expect(localTime("2026-12-12T08:00")).toBe("2026-12-12 08:00");
    expect(localTime("not-a-time")).toBe("not-a-time");
  });
});
