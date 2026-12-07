/**
 * 点外部关闭：下拉菜单、更多菜单这类浮层，点自身以外的区域时收起。
 *
 * 之前每个浮层各写一份 pointerdown 处理器并手动 add/removeEventListener，
 * 容易漏摘监听。这里统一挂载与清理，页面只声明「哪个 ref 是浮层、哪个状态控制开合」。
 */
import { onBeforeUnmount, onMounted, type Ref } from "vue";

export interface DismissableOptions {
  /** 控制浮层开合的布尔状态。 */
  open: Ref<boolean>;
  /** 浮层容器的 ref；点在它内部不会关闭。 */
  container: Ref<HTMLElement | null>;
}

export function useDismissable(...items: DismissableOptions[]) {
  const onPointerDown = (e: PointerEvent) => {
    const target = e.target as Node | null;
    for (const item of items) {
      if (!item.open.value) continue;
      if (item.container.value?.contains(target)) continue;
      item.open.value = false;
    }
  };

  onMounted(() => document.addEventListener("pointerdown", onPointerDown));
  onBeforeUnmount(() => document.removeEventListener("pointerdown", onPointerDown));
}
