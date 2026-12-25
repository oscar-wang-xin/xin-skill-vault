/**
 * 焦点陷阱：抽屉与弹层打开时把键盘焦点关进去，关闭时还给触发它的控件。
 *
 * 之前的问题：`role="dialog"` 写了，但焦点留在背景按钮上，
 * Tab 会一路跑到侧边栏，键盘用户等于没有弹层。
 *
 * 多个弹层叠加时（例如抽屉上再开分发弹窗），只有栈顶那一层处理 Tab
 * 和归还焦点，避免底层弹层把焦点抢回去。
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

interface Trap {
  container: Ref<HTMLElement | null>;
}

/** 后挂载/后打开的弹层排在栈顶。 */
const traps: Trap[] = [];

/** 弹层打开时让背景不可聚焦、不可点击；全局弹层额外锁住页面滚动。 */
const inertCounts = new Map<HTMLElement, number>();
let scrollLocks = 0;
let previousOverflow = "";

const lockElement = (el: HTMLElement) => {
  const count = inertCounts.get(el) ?? 0;
  if (count === 0) el.inert = true;
  inertCounts.set(el, count + 1);
};

const unlockElement = (el: HTMLElement) => {
  const count = inertCounts.get(el) ?? 0;
  if (count <= 1) {
    inertCounts.delete(el);
    el.inert = false;
  } else {
    inertCounts.set(el, count - 1);
  }
};

const lockScroll = () => {
  if (scrollLocks++ === 0) {
    previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
  }
};

const unlockScroll = () => {
  if (scrollLocks > 0 && --scrollLocks === 0) document.body.style.overflow = previousOverflow;
};

/**
 * 隔离背景焦点与点击。
 *
 * 全局弹层（无 scope）：沿 DOM 向上 inert 所有兄弟节点并锁 body 滚动。
 * 局部弹层（传 scope，如 "#prompt-list-layer"）：只 inert 目标容器内部的兄弟节点
 * 以及目标容器自身的兄弟节点，不触碰侧边导航 / 顶部栏，也不锁 body 滚动。
 */
const isolateBackground = (
  root: HTMLElement,
  boundary?: HTMLElement | null,
  local = false,
): HTMLElement[] => {
  const targets: HTMLElement[] = [];
  // scope 找不到或不在容器祖先链上时，退化为只隔离遮罩所在的这一级，避免误伤整个 #app。
  const scopeEl = local ? (boundary && boundary.contains(root) ? boundary : null) : null;
  let node: HTMLElement | null = root;
  while (node?.parentElement) {
    for (const sibling of Array.from(node.parentElement.children)) {
      if (!(sibling instanceof HTMLElement) || sibling === node) continue;
      if (/^(SCRIPT|STYLE|LINK|META|TEMPLATE)$/.test(sibling.tagName)) continue;
      // 遮罩本身要保留点击关闭能力，不能被一起 inert。
      if (sibling.classList.contains("drawer-scrim")) continue;
      lockElement(sibling);
      targets.push(sibling);
    }
    if (local && (node === scopeEl || !scopeEl)) break;
    node = node.parentElement;
  }
  if (!local) lockScroll();
  return targets;
};

const releaseIsolation = (targets: HTMLElement[]) => {
  for (const el of targets) unlockElement(el);
  unlockScroll();
};

export function useFocusTrap(
  active: Ref<boolean>,
  container: Ref<HTMLElement | null>,
  scope?: string | Ref<HTMLElement | null>,
) {
  const entry: Trap = { container };
  /** 快速开合时让已经过期的 enter 失效，避免关闭后又被抢一次焦点。 */
  let generation = 0;
  let isolated: HTMLElement[] = [];
  let lastActive: HTMLElement | null = null;
  /** 点击不聚焦的元素（比如行里的文字 div）时，activeElement 还是 body，
   *  这时用按下时的最近可聚焦祖先作为归还目标 */
  let pointerTarget: HTMLElement | null = null;

  const isTop = () => traps[traps.length - 1] === entry;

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
    if (e.key !== "Tab" || !active.value || !isTop()) return;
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

  const enter = async () => {
    const current = ++generation;
    if (!traps.includes(entry)) traps.push(entry);
    lastActive = (document.activeElement as HTMLElement) ?? null;
    await nextTick();
    if (current !== generation || !active.value) return;
    const root = container.value;
    if (!root) return;
    if (!isolated.length) {
      const boundary = scope
        ? typeof scope === "string"
          ? document.querySelector<HTMLElement>(scope)
          : scope.value
        : null;
      isolated = isolateBackground(root, boundary, scope !== undefined);
    }
    const list = focusables();
    (list[0] ?? root).focus();
  };

  const leave = (restore: boolean) => {
    generation++;
    if (isolated.length) {
      releaseIsolation(isolated);
      isolated = [];
    }
    const wasTop = isTop();
    const index = traps.indexOf(entry);
    if (index >= 0) traps.splice(index, 1);
    if (restore && wasTop) {
      const target = lastActive && lastActive !== document.body ? lastActive : pointerTarget;
      if (target?.isConnected) target.focus();
    }
    lastActive = null;
    pointerTarget = null;
  };

  watch(active, (open) => {
    if (open) void enter();
    else leave(true);
  });

  onMounted(async () => {
    document.addEventListener("keydown", onKeydown, true);
    document.addEventListener("pointerdown", onPointerDown, true);
    // 组件本身就是「打开时才挂载」的弹层：没有从关到开的 watch 时机，
    // 挂载时直接接管焦点，并记住触发它的控件。
    if (active.value) await enter();
  });

  onBeforeUnmount(() => {
    document.removeEventListener("keydown", onKeydown, true);
    document.removeEventListener("pointerdown", onPointerDown, true);
    leave(active.value);
  });
}