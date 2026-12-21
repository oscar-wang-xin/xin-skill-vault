/**
 * tablist 的键盘导航。
 *
 * WAI-ARIA 的 tabs 模式要求方向键在标签之间移动，但一套 tablist 只有一个 Tab 停靠点；
 * 只要在 role="tablist" 的容器上挂一次 keydown，就能覆盖容器里的所有 role="tab"。
 *
 * 选中的标签在切换后立即生效（与鼠标点击一致），所以拿到下一个标签后
 * 直接派发一次 click，避免模板里为每个 tablist 各写一份选中逻辑。
 */
export interface TablistKeysApi {
  /** 绑到 role="tablist" 容器的 @keydown。 */
  onTablistKeydown(event: KeyboardEvent): void;
}

const NEXT_KEYS = new Set(["ArrowRight", "ArrowDown"]);
const PREV_KEYS = new Set(["ArrowLeft", "ArrowUp"]);

export function useTablistKeys(): TablistKeysApi {
  const onTablistKeydown = (event: KeyboardEvent) => {
    const root = event.currentTarget as HTMLElement | null;
    if (!root) return;
    const tabs = Array.from(root.querySelectorAll<HTMLElement>('[role="tab"]:not([disabled])'));
    if (tabs.length < 2) return;

    // 兜底：选中的那个页签没被渲染（v-if）时，组里可能一个 Tab 停靠点都没有——
    // 把第一个页签设成 tabindex=0，保证键盘还能 Tab 进这组 tablist。
    if (!root.querySelector('[role="tab"][tabindex="0"]')) tabs[0].setAttribute("tabindex", "0");

    const focused = tabs.indexOf(window.document.activeElement as HTMLElement);
    // 焦点还没落在某个标签上时（比如从 tablist 容器进来），从已选中的那个开始算。
    const from =
      focused >= 0
        ? focused
        : Math.max(0, tabs.findIndex((tab) => tab.getAttribute("aria-selected") === "true"));

    let next: number;
    if (NEXT_KEYS.has(event.key)) next = (from + 1) % tabs.length;
    else if (PREV_KEYS.has(event.key)) next = (from - 1 + tabs.length) % tabs.length;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = tabs.length - 1;
    else return;

    event.preventDefault();
    const target = tabs[next];
    target.focus();
    target.click();
  };

  return { onTablistKeydown };
}
