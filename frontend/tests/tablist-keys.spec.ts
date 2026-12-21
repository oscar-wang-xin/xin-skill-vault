/**
 * tablist 的方向键：左右移动并激活，Home/End 到首尾。
 */
import { beforeEach, describe, expect, it } from "vitest";

import { useTablistKeys } from "@/composables/useTablistKeys";

function buildTabs() {
  const root = document.createElement("div");
  root.setAttribute("role", "tablist");
  for (const label of ["first", "second", "third"]) {
    const tab = document.createElement("button");
    tab.type = "button";
    tab.setAttribute("role", "tab");
    tab.setAttribute("aria-selected", label === "first" ? "true" : "false");
    tab.textContent = label;
    root.appendChild(tab);
  }
  document.body.appendChild(root);
  return root;
}

describe("useTablistKeys", () => {
  let root: HTMLDivElement;

  beforeEach(() => {
    document.body.innerHTML = "";
    root = buildTabs();
    const { onTablistKeydown } = useTablistKeys();
    root.addEventListener("keydown", onTablistKeydown);
    (root.children[0] as HTMLElement).focus();
  });

  const press = (key: string) => {
    root.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
    return document.activeElement as HTMLElement;
  };

  it("moves focus and selection with the arrow keys", () => {
    expect(press("ArrowRight").textContent).toBe("second");
    expect(press("ArrowLeft").textContent).toBe("first");
    // 到末尾继续右移会回到第一个
    expect(press("ArrowLeft").textContent).toBe("third");
  });

  it("jumps to the ends with Home and End", () => {
    expect(press("End").textContent).toBe("third");
    expect(press("Home").textContent).toBe("first");
  });

  it("ignores unrelated keys", () => {
    expect(press("a").textContent).toBe("first");
  });
});
