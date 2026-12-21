/**
 * 渲染远程 Markdown 的容器共用的链接点击守卫：https 交给系统浏览器、#锚点 容器内滚动、其它一律吞掉。
 */
import { afterEach, describe, expect, it, vi } from "vitest";

const { withToast } = vi.hoisted(() => ({ withToast: vi.fn() }));

vi.mock("@/lib/external-link", () => ({
  openExternalWithToast: (...args: unknown[]) => withToast(...args),
}));

import { onMarkdownLinkClick } from "@/lib/markdown-links";

const toast = (() => {}) as unknown as (text: string) => void;

function listen(opts: { scope?: () => HTMLElement | null } = {}) {
  const state = { handled: false };
  const handler = (ev: Event) => {
    state.handled = onMarkdownLinkClick(ev as MouseEvent, { toast, ...opts });
  };
  document.body.addEventListener("click", handler);
  return { state, stop: () => document.body.removeEventListener("click", handler) };
}

afterEach(() => {
  document.body.innerHTML = "";
  withToast.mockReset();
});

describe("onMarkdownLinkClick", () => {
  it("intercepts https links and hands them to the system browser", () => {
    document.body.innerHTML = '<a id="a" href="https://example.com/x">x</a>';
    const { state, stop } = listen();
    const ev = new MouseEvent("click", { bubbles: true, cancelable: true });
    document.getElementById("a")!.dispatchEvent(ev);
    stop();

    expect(ev.defaultPrevented).toBe(true);
    expect(withToast).toHaveBeenCalledWith("https://example.com/x", toast);
    expect(state.handled).toBe(true);
  });

  it("scrolls to anchors inside the given scope", () => {
    document.body.innerHTML =
      '<div id="scope"><h2 id="sec">S</h2></div><a id="a" href="#sec">jump</a>';
    const scope = document.getElementById("scope")!;
    const scroll = vi.fn();
    (document.getElementById("sec") as HTMLElement).scrollIntoView = scroll;
    const { stop } = listen({ scope: () => scope });

    const ev = new MouseEvent("click", { bubbles: true, cancelable: true });
    document.getElementById("a")!.dispatchEvent(ev);
    stop();

    expect(ev.defaultPrevented).toBe(true);
    expect(scroll).toHaveBeenCalled();
    expect(withToast).not.toHaveBeenCalled();
  });

  it("swallows relative or javascript: hrefs without opening them", () => {
    document.body.innerHTML = '<a id="a" href="docs/a.md">a</a><a id="b" href="javascript:alert(1)">b</a>';
    const { stop } = listen();
    for (const id of ["a", "b"]) {
      const ev = new MouseEvent("click", { bubbles: true, cancelable: true });
      document.getElementById(id)!.dispatchEvent(ev);
      expect(ev.defaultPrevented).toBe(true);
    }
    stop();
    expect(withToast).not.toHaveBeenCalled();
  });

  it("ignores clicks that are not on a link", () => {
    document.body.innerHTML = "<p id='t'>plain text</p>";
    const { state, stop } = listen();
    const ev = new MouseEvent("click", { bubbles: true, cancelable: true });
    document.getElementById("t")!.dispatchEvent(ev);
    stop();

    expect(ev.defaultPrevented).toBe(false);
    expect(state.handled).toBe(false);
    expect(withToast).not.toHaveBeenCalled();
  });
});
