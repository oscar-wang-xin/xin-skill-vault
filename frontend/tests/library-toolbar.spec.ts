import { describe, expect, it } from "vitest";

import { tierForWidth } from "@/lib/library-toolbar";

describe("tierForWidth", () => {
  it("widens to the two-row layout from 1180px", () => {
    expect(tierForWidth(1440)).toBe(0);
    expect(tierForWidth(1180)).toBe(0);
    expect(tierForWidth(1179)).toBe(1);
  });

  it("keeps the single row down to 720px", () => {
    expect(tierForWidth(900)).toBe(1);
    expect(tierForWidth(720)).toBe(1);
    expect(tierForWidth(719)).toBe(2);
  });

  it("collapses to icons below 720px", () => {
    expect(tierForWidth(704)).toBe(2);
    expect(tierForWidth(360)).toBe(2);
  });
});