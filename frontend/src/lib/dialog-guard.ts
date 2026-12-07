/**
 * 全局弹窗模式拦截。
 *
 * 各弹窗仍保留自己的 `@click.self="close"`；这里在捕获阶段拦下直接落在
 * 遮罩上的点击：
 * - modal：阻止事件继续传播，弹窗必须显式关闭（关闭按钮 / Esc）；
 * - backdrop：不拦截，保持原有「点空白关闭」。
 *
 * 弹窗面板内部的点击目标不是遮罩本身，因此不受影响。
 */

const isOverlay = (el: Element): boolean =>
  el.classList.contains("overlay") || el.classList.contains("cmp-backdrop");

const onBackdropPointer = (event: Event) => {
  if (document.documentElement.dataset.dialogMode !== "modal") return;
  const target = event.target;
  if (!(target instanceof Element) || !isOverlay(target)) return;
  event.stopPropagation();
};

let restore: (() => void) | null = null;

/** 安装一次；App 挂载时调用，卸载时还原。 */
export function installDialogGuard(): () => void {
  if (restore) return restore;
  const options: AddEventListenerOptions = { capture: true };
  document.addEventListener("pointerdown", onBackdropPointer, options);
  document.addEventListener("click", onBackdropPointer, options);
  restore = () => {
    document.removeEventListener("pointerdown", onBackdropPointer, options);
    document.removeEventListener("click", onBackdropPointer, options);
    restore = null;
  };
  return restore;
}
