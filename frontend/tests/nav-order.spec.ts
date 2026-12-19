import { describe, expect, it } from "vitest";

import { applyNavOrder, loadNavOrder, reorderNav, saveNavOrder } from "@/lib/nav-order";

const groups = [
  { key: "g1", items: [{ path: "/a" }, { path: "/b" }, { path: "/c" }] },
  { key: "g2", items: [{ path: "/x" }] },
];

describe("nav order", () => {
  it("reorderNav moves an item to the target position", () => {
    expect(reorderNav(groups[0].items, "/a", "/c")).toEqual(["/b", "/c", "/a"]);
    expect(reorderNav(groups[0].items, "/c", "/a")).toEqual(["/c", "/a", "/b"]);
  });

  it("reorderNav ignores unknown paths and self-moves", () => {
    expect(reorderNav(groups[0].items, "/a", "/a")).toEqual(["/a", "/b", "/c"]);
    expect(reorderNav(groups[0].items, "/nope", "/a")).toEqual(["/a", "/b", "/c"]);
  });

  it("applyNavOrder follows the saved order and appends unlisted items", () => {
    const out = applyNavOrder(groups, { g1: ["/c", "/a"] });
    expect(out[0].items.map((item) => item.path)).toEqual(["/c", "/a", "/b"]);
  });

  it("applyNavOrder leaves groups without a saved order untouched", () => {
    const out = applyNavOrder(groups, {});
    expect(out[0].items.map((item) => item.path)).toEqual(["/a", "/b", "/c"]);
    expect(out[1].items.map((item) => item.path)).toEqual(["/x"]);
  });

  it("loadNavOrder ignores malformed payloads", () => {
    localStorage.setItem("xsv2-nav-order", "not json");
    expect(loadNavOrder()).toEqual({});

    localStorage.setItem("xsv2-nav-order", JSON.stringify({ g1: ["/a"], bad: [1, 2] }));
    expect(loadNavOrder()).toEqual({ g1: ["/a"] });

    localStorage.removeItem("xsv2-nav-order");
  });

  it("saveNavOrder round-trips", () => {
    saveNavOrder({ g1: ["/c", "/b"] });
    expect(loadNavOrder()).toEqual({ g1: ["/c", "/b"] });
    localStorage.removeItem("xsv2-nav-order");
  });
});
