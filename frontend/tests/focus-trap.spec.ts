/**
 * 焦点陷阱：弹层挂载即接管焦点，Tab 在首尾之间循环。
 *
 * 之前「打开时挂载」的弹窗没有从关到开的时机，焦点留在背景上；
 * onMounted 分支就是补这个场景。
 */
import fs from "node:fs";
import path from "node:path";

import { mount } from "@vue/test-utils";
import { defineComponent, h, nextTick, ref } from "vue";
import { describe, expect, it } from "vitest";

import { useFocusTrap } from "@/composables/useFocusTrap";

const walk = (dir: string): string[] =>
  fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    return entry.isDirectory() ? walk(full) : [full];
  });

const flush = async () => {
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, 0));
};

describe("modal focus traps", () => {
  // 新增弹窗最容易漏的就是焦点陷阱；用源码扫描把这条约束钉住。
  it("wires a trap and a focusable container into every modal", () => {
    const files = walk(path.resolve("src/components")).filter((file) => file.endsWith(".vue"));
    const missing = files.filter((file) => {
      const source = fs.readFileSync(file, "utf8");
      return (
        source.includes('aria-modal="true"') &&
        (!source.includes("useFocusTrap") || !source.includes('tabindex="-1"'))
      );
    });
    expect(missing.map((file) => path.basename(file))).toEqual([]);
  });
});

describe("useFocusTrap", () => {
  it("takes focus on mount and wraps Tab", async () => {
    const Comp = defineComponent({
      setup() {
        const el = ref<HTMLElement | null>(null);
        useFocusTrap(ref(true), el);
        return () =>
          h("div", { ref: el, tabindex: -1 }, [
            h("button", { id: "first" }, "A"),
            h("button", { id: "second" }, "B"),
          ]);
      },
    });

    // jsdom 没有布局：getClientRects 恒为空，焦点陷阱会判成「全部不可见」。
    const original = HTMLElement.prototype.getClientRects;
    HTMLElement.prototype.getClientRects = function () {
      return [{ width: 1, height: 1 }] as unknown as DOMRectList;
    };

    const wrapper = mount(Comp, { attachTo: document.body });
    await flush();
    expect(document.activeElement?.id).toBe("first");

    document.getElementById("second")?.focus();
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", bubbles: true, cancelable: true }));
    expect(document.activeElement?.id).toBe("first");

    wrapper.unmount();
    HTMLElement.prototype.getClientRects = original;
  });

  // 常驻挂载、靠 open 切换的弹窗走的是 watch 分支，不能只测挂载。
  it("takes focus when active flips true and restores it on close", async () => {
    const original = HTMLElement.prototype.getClientRects;
    HTMLElement.prototype.getClientRects = function () {
      return [{ width: 1, height: 1 }] as unknown as DOMRectList;
    };

    const Comp = defineComponent({
      setup() {
        const active = ref(false);
        const el = ref<HTMLElement | null>(null);
        useFocusTrap(active, el);
        return { active, el };
      },
      template: `
        <div>
          <button id="trigger" @click="active = true">open</button>
          <div v-if="active" ref="el" tabindex="-1" role="dialog">
            <button id="inside">inside</button>
          </div>
        </div>
      `,
    });

    const wrapper = mount(Comp, { attachTo: document.body });
    document.getElementById("trigger")?.focus();
    wrapper.vm.active = true;
    await flush();
    expect(document.activeElement?.id).toBe("inside");
    expect((document.getElementById("trigger") as HTMLElement).inert).toBe(true);
    expect(document.body.style.overflow).toBe("hidden");

    wrapper.vm.active = false;
    await flush();
    expect(document.activeElement?.id).toBe("trigger");
    expect((document.getElementById("trigger") as HTMLElement).inert).toBe(false);
    expect(document.body.style.overflow).toBe("");

    wrapper.unmount();
    HTMLElement.prototype.getClientRects = original;
  });

  // 抽屉上再开弹窗时，底层陷阱不能把焦点抢回去。
  it("lets only the topmost trap handle Tab and restore focus", async () => {
    const original = HTMLElement.prototype.getClientRects;
    HTMLElement.prototype.getClientRects = function () {
      return [{ width: 1, height: 1 }] as unknown as DOMRectList;
    };

    const Comp = defineComponent({
      setup() {
        const parentOpen = ref(true);
        const childOpen = ref(false);
        const parentEl = ref<HTMLElement | null>(null);
        const childEl = ref<HTMLElement | null>(null);
        useFocusTrap(parentOpen, parentEl);
        useFocusTrap(childOpen, childEl);
        return { parentOpen, childOpen, parentEl, childEl };
      },
      template: `
        <div>
          <button id="trigger">open</button>
          <div v-if="parentOpen" ref="parentEl" tabindex="-1" role="dialog">
            <button id="parent-first">parent</button>
          </div>
          <div v-if="childOpen" ref="childEl" tabindex="-1" role="dialog">
            <button id="child-first">child A</button>
            <button id="child-last">child B</button>
          </div>
        </div>
      `,
    });

    const wrapper = mount(Comp, { attachTo: document.body });
    await flush();
    expect(document.activeElement?.id).toBe("parent-first");

    wrapper.vm.childOpen = true;
    await flush();
    expect(document.activeElement?.id).toBe("child-first");

    document.getElementById("child-last")?.focus();
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", bubbles: true, cancelable: true }));
    expect(document.activeElement?.id).toBe("child-first");

    wrapper.vm.childOpen = false;
    await flush();
    expect(document.activeElement?.id).toBe("parent-first");

    wrapper.unmount();
    HTMLElement.prototype.getClientRects = original;
  });
});