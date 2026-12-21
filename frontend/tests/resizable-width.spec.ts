import { beforeEach, describe, expect, it } from "vitest";
import { defineComponent, h, nextTick } from "vue";
import { mount } from "@vue/test-utils";

import { useResizableWidth } from "@/composables/useResizableWidth";

const setup = (opts = { initial: 240, min: 180, max: 400 }) => {
  let api!: ReturnType<typeof useResizableWidth>;
  mount(
    defineComponent({
      setup() {
        api = useResizableWidth(opts);
        return () => h("div");
      },
    }),
  );
  return api;
};

const pointer = (type: string, clientX: number) => {
  const e = new Event(type, { bubbles: true }) as PointerEvent;
  Object.defineProperty(e, "clientX", { value: clientX });
  return e;
};

describe("useResizableWidth", () => {
  beforeEach(() => {
    document.body.className = "";
  });

  it("starts at the initial width", () => {
    expect(setup().width.value).toBe(240);
  });

  it("follows the pointer while dragging", async () => {
    const api = setup();
    api.start(pointer("pointerdown", 100));
    window.dispatchEvent(pointer("pointermove", 160));
    await nextTick();
    expect(api.width.value).toBe(300);
  });

  it("clamps to the configured range", async () => {
    const api = setup();

    api.start(pointer("pointerdown", 100));
    window.dispatchEvent(pointer("pointermove", -500));
    await nextTick();
    expect(api.width.value).toBe(180);

    api.start(pointer("pointerdown", 100));
    window.dispatchEvent(pointer("pointermove", 9999));
    await nextTick();
    expect(api.width.value).toBe(400);
  });

  it("resets to the initial width on double click", async () => {
    const api = setup();
    api.start(pointer("pointerdown", 100));
    window.dispatchEvent(pointer("pointermove", 200));
    await nextTick();
    expect(api.width.value).toBe(340);

    api.reset();
    await nextTick();
    expect(api.width.value).toBe(240);
  });

  it("marks the body while dragging and clears it on release", async () => {
    const api = setup();
    api.start(pointer("pointerdown", 100));
    expect(document.body.classList.contains("resizing")).toBe(true);

    window.dispatchEvent(pointer("pointerup", 100));
    await nextTick();
    expect(document.body.classList.contains("resizing")).toBe(false);
  });

  // 触屏 / 触控笔被系统接管时只有 pointercancel，不处理就会一直卡在拖拽态。
  it("ends the drag on pointercancel", async () => {
    const api = setup();
    api.start(pointer("pointerdown", 100));
    expect(api.dragging.value).toBe(true);

    window.dispatchEvent(pointer("pointercancel", 100));
    await nextTick();
    expect(api.dragging.value).toBe(false);
    expect(document.body.classList.contains("resizing")).toBe(false);

    const before = api.width.value;
    window.dispatchEvent(pointer("pointermove", 380));
    await nextTick();
    expect(api.width.value).toBe(before);
  });

  // 卸载时若仍在拖拽，监听必须摘掉，否则会一直跟着指针改宽度。
  it("stops tracking after the owner unmounts mid-drag", async () => {
    let api!: ReturnType<typeof useResizableWidth>;
    const wrapper = mount(
      defineComponent({
        setup() {
          api = useResizableWidth({ initial: 240, min: 180, max: 400 });
          return () => h("div");
        },
      }),
    );

    api.start(pointer("pointerdown", 100));
    wrapper.unmount();

    const before = api.width.value;
    window.dispatchEvent(pointer("pointermove", 300));
    await nextTick();
    expect(api.width.value).toBe(before);
    expect(document.body.classList.contains("resizing")).toBe(false);
  });
});
