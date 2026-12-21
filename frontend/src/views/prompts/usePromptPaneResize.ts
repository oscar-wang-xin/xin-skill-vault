/**
 * 提示词页的列宽拖拽：分类栏宽度、分类 / 编辑区左右分栏比例。
 */
import { ref } from "vue";

export function usePromptPaneResize() {
  /** 分类栏宽度：默认值即双击复位值，两者必须一致。 */
  const SIDE_W_DEFAULT = 160;
  const SIDE_W_MIN = 130;
  const SIDE_W_MAX = 360;
  const sideW = ref(SIDE_W_DEFAULT);

  /** 分类列 / 编辑区左右两栏的可拖拽宽度 */
  const splitPct = ref(66);

  /* ---------- 列宽拖拽 ---------- */
  const dragX = (e: PointerEvent, onMove: (ev: PointerEvent) => void) => {
    e.preventDefault();
    const move = (ev: PointerEvent) => onMove(ev);
    // pointercancel 也要解绑：拖动中被系统打断（切窗口、触控中断）不会发 pointerup。
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      window.removeEventListener("pointercancel", up);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
    window.addEventListener("pointercancel", up);
  };

  const startSideDrag = (e: PointerEvent) => {
    const startX = e.clientX;
    const startW = sideW.value;
    dragX(e, (ev) => {
      sideW.value = Math.min(SIDE_W_MAX, Math.max(SIDE_W_MIN, startW + (ev.clientX - startX)));
    });
  };

  const startSplitDrag = (e: PointerEvent) => {
    const host = (e.currentTarget as HTMLElement).parentElement;
    if (!host) return;
    const rect = host.getBoundingClientRect();
    dragX(e, (ev) => {
      const pct = ((ev.clientX - rect.left) / rect.width) * 100;
      splitPct.value = Math.min(80, Math.max(38, pct));
    });
  };

  return { SIDE_W_DEFAULT, sideW, splitPct, startSideDrag, startSplitDrag };
}
