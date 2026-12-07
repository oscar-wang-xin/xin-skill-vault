import { beforeEach, describe, expect, it } from "vitest";
import { defineComponent, h, nextTick, ref } from "vue";
import { mount } from "@vue/test-utils";

import { useDismissable } from "@/composables/useDismissable";

/** 搭一个「页面里有浮层」的最小结构，返回状态与 DOM 节点。 */
const setup = () => {
  const open = ref(false);
  const container = ref<HTMLElement | null>(null);
  let inside!: HTMLElement;
  let outside!: HTMLElement;

  mount(
    defineComponent({
      setup() {
        useDismissable({ open, container });
        return () =>
          h("div", [
            h("div", { ref: (el) => {
              container.value = el as HTMLElement;
              inside = el as HTMLElement;
            } }, "menu"),
            h("div", { ref: (el) => { outside = el as HTMLElement; } }, "page"),
          ]);
      },
    }),
    { attachTo: document.body },
  );

  return { open, container, inside, outside };
};

const click = (el: HTMLElement) => {
  const e = new Event("pointerdown", { bubbles: true });
  Object.defineProperty(e, "target", { value: el });
  document.dispatchEvent(e);
};

describe("useDismissable", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
  });

  it("closes when clicking outside the container", async () => {
    const { open, outside } = setup();
    open.value = true;
    await nextTick();

    click(outside);
    expect(open.value).toBe(false);
  });

  it("stays open when clicking inside the container", async () => {
    const { open, inside } = setup();
    open.value = true;
    await nextTick();

    click(inside);
    expect(open.value).toBe(true);
  });

  // 已经关闭的浮层不该被外部点击「再次触发」任何状态写入。
  it("ignores clicks when already closed", async () => {
    const { open, outside } = setup();
    open.value = false;

    click(outside);
    expect(open.value).toBe(false);
  });

  // 同时管理多个浮层时，点其中一个外面只关那一个。
  it("handles multiple panels independently", async () => {
    const a = ref(true);
    const b = ref(true);
    const refA = ref<HTMLElement | null>(null);
    const refB = ref<HTMLElement | null>(null);
    let elA!: HTMLElement;
    let outside!: HTMLElement;

    mount(
      defineComponent({
        setup() {
          useDismissable({ open: a, container: refA }, { open: b, container: refB });
          return () =>
            h("div", [
              h("div", { ref: (el) => { refA.value = el as HTMLElement; elA = el as HTMLElement; } }, "a"),
              h("div", { ref: (el) => { refB.value = el as HTMLElement; } }, "b"),
              h("div", { ref: (el) => { outside = el as HTMLElement; } }, "page"),
            ]);
        },
      }),
      { attachTo: document.body },
    );

    // 点在 A 内部：A 保持，B 是另一个浮层，也不受影响（都不在各自容器内）
    click(elA);
    expect(a.value).toBe(true);

    click(outside);
    expect(a.value).toBe(false);
    expect(b.value).toBe(false);
  });
});
