/**
 * 可拖拽宽度：按住分隔条左右拖动调整某一列的宽度，双击复位。
 *
 * 拖拽期间把 pointermove / pointerup 挂到 window，
 * 这样指针移出分隔条甚至移出窗口也不会丢失跟手。
 */
import { onBeforeUnmount, ref } from "vue";

export interface ResizableWidthOptions {
  /** 初始宽度，也是双击复位的目标值。 */
  initial: number;
  /** 最小宽度。 */
  min: number;
  /** 最大宽度。 */
  max: number;
}

export function useResizableWidth({ initial, min, max }: ResizableWidthOptions) {
  const width = ref(initial);
  const dragging = ref(false);
  let startX = 0;
  let startWidth = 0;

  const clamp = (value: number) => Math.min(max, Math.max(min, value));

  const onMove = (e: PointerEvent) => {
    if (!dragging.value) return;
    width.value = clamp(startWidth + (e.clientX - startX));
  };

  const stop = () => {
    if (!dragging.value) return;
    dragging.value = false;
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerup", stop);
    // 触屏 / 触控笔被系统或手势接管时只有 pointercancel，不接就会一直卡在拖拽态。
    window.removeEventListener("pointercancel", stop);
    document.body.classList.remove("resizing");
  };

  /** 绑定到分隔条的 pointerdown。 */
  const start = (e: PointerEvent) => {
    e.preventDefault();
    // 已在拖拽时只更新起点，不重复挂监听
    if (!dragging.value) {
      window.addEventListener("pointermove", onMove);
      window.addEventListener("pointerup", stop);
      window.addEventListener("pointercancel", stop);
      // 拖动时统一拉伸光标，避免经过其它元素时闪回箭头
      document.body.classList.add("resizing");
    }
    dragging.value = true;
    startX = e.clientX;
    startWidth = width.value;
  };

  /** 双击复位到初始宽度。 */
  const reset = () => {
    width.value = initial;
  };

  // 组件卸载时可能仍在拖拽，清掉监听避免泄漏
  onBeforeUnmount(stop);

  return { width, dragging, start, stop, reset };
}
