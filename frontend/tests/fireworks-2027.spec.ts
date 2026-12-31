import { afterEach, describe, expect, it, vi } from "vitest";

import { isBlankClickTarget } from "@/lib/fireworks-2027";

const el = (html: string): Element => {
  const d = document.createElement("div");
  d.innerHTML = html;
  return d.firstElementChild as Element;
};

describe("isBlankClickTarget（2027 烟花彩蛋）", () => {
  afterEach(() => vi.restoreAllMocks());

  it("没有交互语义的容器算空白", () => {
    expect(isBlankClickTarget(el('<div class="view"></div>'))).toBe(true);
  });

  it("按钮 / 链接 / 输入框及其子元素不算空白", () => {
    expect(isBlankClickTarget(el("<button></button>"))).toBe(false);
    expect(isBlankClickTarget(el("<button><span>x</span></button>").firstElementChild)).toBe(false);
    expect(isBlankClickTarget(el('<a href="#">x</a>'))).toBe(false);
    expect(isBlankClickTarget(el("<input>"))).toBe(false);
    expect(isBlankClickTarget(el("<textarea></textarea>"))).toBe(false);
    expect(isBlankClickTarget(el("<select><option>a</option></select>"))).toBe(false);
    expect(isBlankClickTarget(el("<table><tbody><tr><td>x</td></tr></tbody></table>").querySelector("td"))).toBe(false);
  });

  it("带 role 的交互元素不算空白", () => {
    expect(isBlankClickTarget(el('<div role="button"></div>'))).toBe(false);
    expect(isBlankClickTarget(el('<div role="tab"><span></span></div>').firstElementChild)).toBe(false);
  });

  it("弹层（.overlay / dialog）里的点击不算空白", () => {
    expect(isBlankClickTarget(el('<div class="overlay"><div class="panel"></div></div>').firstElementChild)).toBe(false);
    expect(isBlankClickTarget(el('<div role="dialog"><p>x</p></div>').firstElementChild)).toBe(false);
  });

  it("指针光标的元素不算空白", () => {
    const d = el('<div class="view"></div>') as HTMLElement;
    d.style.cursor = "pointer";
    document.body.appendChild(d);
    try {
      expect(isBlankClickTarget(d)).toBe(false);
    } finally {
      d.remove();
    }
  });

  it("有文字选区时不算空白（避免拖选文字后误触）", () => {
    const blank = el('<div class="view"></div>');
    expect(isBlankClickTarget(blank)).toBe(true);
    vi.spyOn(window, "getSelection").mockReturnValue({ toString: () => "选中的文字" } as unknown as Selection);
    expect(isBlankClickTarget(blank)).toBe(false);
  });

  it("null 或非元素 target 不算空白", () => {
    expect(isBlankClickTarget(null)).toBe(false);
    expect(isBlankClickTarget(document)).toBe(false);
  });
});
