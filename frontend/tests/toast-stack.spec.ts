import { beforeEach, describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

import ToastStack from "@/components/ToastStack.vue";
import { useUiStore } from "@/stores/ui";

describe("toast stack", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    document.body.innerHTML = "";
  });

  it("renders toasts", async () => {
    const pinia = createPinia();
    setActivePinia(pinia);
    const ui = useUiStore();
    const wrapper = mount(ToastStack, { global: { plugins: [pinia] } });

    ui.toast("已复制", "ok");
    await wrapper.vm.$nextTick();

    const toast = document.body.querySelector(".toast");
    expect(toast).toBeTruthy();
    expect(toast!.textContent).toContain("已复制");
  });

  // 弹窗都用 Teleport 追加到 body 末尾；提示必须在 body 下才不会被压住。
  it("teleports the toast container to body so dialogs cannot cover it", async () => {
    mount(ToastStack, { global: { plugins: [createPinia()] } });

    const stack = document.body.querySelector(".toasts");
    expect(stack).toBeTruthy();
    expect(stack!.parentElement).toBe(document.body);
  });
});
