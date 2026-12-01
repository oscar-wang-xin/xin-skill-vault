/**
 * 焦点陷阱：抽屉与弹层打开时把键盘焦点关进去，关闭时还给触发它的控件。
 *
 * 之前的问题：`role="dialog"` 写了，但焦点留在背景按钮上，
 * Tab 会一路跑到侧边栏，键盘用户等于没有弹层。
 */
import { nextTick, onBeforeUnmount, onMounted, watch, type Ref } from "vue";

const FOCUSABLE = [
  "a[href]",
  "button:not([disabled])",
  "input:not([disabled])",
  "select:not([disabled])",
  "textarea:not([disabled])",
  '[tabindex]:not([tabindex="-1"])',
].join(",");

const visible = (el: HTMLElement) => el.offsetParent !== null || el.getClientRects().length > 0;

export function useFocusTrap(active: Ref<boolean>, container: Ref<HTMLElement | null>) {
  let lastActive: HTMLElement | null = null;
  /** 点击不聚焦的元素（比如行里的文字 div）时，activeElement 还是 body，
   *  这时用按下时的最近可聚焦祖先作为归还目标 */
  let pointerTarget: HTMLElement | null = null;

  const onPointerDown = (e: Event) => {
    const el = e.target as HTMLElement | null;
    pointerTarget =
      (el?.closest?.('[tabindex], button, a[href], input, select, textarea') as HTMLElement | null) ?? null;
  };

  const focusables = (): HTMLElement[] => {
    const root = container.value;
    if (!root) return [];
    return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(visible);
  };

  const onKeydown = (e: KeyboardEvent) => {
    if (e.key !== "Tab" || !active.value) return;
    const root = container.value;
    if (!root) return;

    const list = focusables();
    if (!list.length) {
      e.preventDefault();
      root.focus();
      return;
    }

    const first = list[0];
    const last = list[list.length - 1];
    const current = document.activeElement as HTMLElement | null;
    const inside = current ? root.contains(current) : false;

    if (e.shiftKey && (!inside || current === first)) {
      e.preventDefault();
      last.focus();
    } else if (!e.shiftKey && (!inside || current === last)) {
      e.preventDefault();
      first.focus();
    }
  };

  watch(active, async (open) => {
    if (open) {
      lastActive = (document.activeElement as HTMLElement) ?? null;
      await nextTick();
      const root = container.value;
      if (!root) return;
      const list = focusables();
      (list[0] ?? root).focus();
    } else {
      const target = lastActive && lastActive !== document.body ? lastActive : pointerTarget;
      if (target?.isConnected) target.focus();
      lastActive = null;
      pointerTarget = null;
    }
  });

  onMounted(() => {
    document.addEventListener("keydown", onKeydown, true);
    document.addEventListener("pointerdown", onPointerDown, true);
  });

  onBeforeUnmount(() => {
    document.removeEventListener("keydown", onKeydown, true);
    document.removeEventListener("pointerdown", onPointerDown, true);
    const target = lastActive && lastActive !== document.body ? lastActive : pointerTarget;
    if (active.value && target?.isConnected) target.focus();
  });
}
