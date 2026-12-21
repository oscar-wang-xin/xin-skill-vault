/**
 * 项目页左栏宽度的拖拽调整（双击复位）。
 */
import { ref } from "vue";

export function useProjectPaneResize() {
  /* ---------- 左栏宽度拖拽 ---------- */

  const sideW = ref(280);
  const MIN_SIDE = 210;
  const MAX_SIDE = 420;
  let dragging = false;
  let dragFromX = 0;
  let dragFromW = 0;

  const onResizeMove = (e: PointerEvent) => {
    if (!dragging) return;
    sideW.value = Math.min(MAX_SIDE, Math.max(MIN_SIDE, dragFromW + (e.clientX - dragFromX)));
  };
  const stopResize = () => {
    dragging = false;
    window.removeEventListener("pointermove", onResizeMove);
    window.removeEventListener("pointerup", stopResize);
  };
  const startResize = (e: PointerEvent) => {
    dragging = true;
    dragFromX = e.clientX;
    dragFromW = sideW.value;
    window.addEventListener("pointermove", onResizeMove);
    window.addEventListener("pointerup", stopResize);
  };
  const resetSide = () => {
    sideW.value = 280;
  };

  return { sideW, startResize, stopResize, resetSide };
}
