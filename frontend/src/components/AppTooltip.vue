<script setup lang="ts">
/**
 * 统一提示层：读 data-tip（没有就退回 title），画自己的小气泡。
 *
 * 三个坑，都是踩过的：
 * 1. 使用独立的 .xtip 命名空间：基础样式里的 .tip 默认 opacity:0，只有配 .tip.on
 *    才可见，混用会让气泡渲染出来、位置也对，但永远透明。
 * 2. 指针在控件自己的图标/文字之间移动时 mouseover+mouseout 会成对触发，
 *    旧写法每次都 hide 再重新计时，手一动气泡就闪没了。用 relatedTarget
 *    判断是否还在同一个控件内。
 * 3. 禁用控件收不到任何指针事件（浏览器直接吞掉，document 上都收不到），
 *    所以让禁用的元素 pointer-events:none，指针落到父元素上，再用
 *    「坐标命中矩形」把它找回来 —— 这样被禁用的按钮也能说明为什么不能点。
 */
import { nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import { translateText } from "@/lib/i18n";

const text = ref("");
const disabled = ref(false);
const visible = ref(false);
const x = ref(0);
const y = ref(0);
const place = ref<"top" | "bottom" | "left" | "right">("top");
const tipEl = ref<HTMLElement | null>(null);
/** 只有长到一行放不下时才允许折行 */
const wrap = ref(false);

let timer: number | null = null;
let current: HTMLElement | null = null;
let stashedTitle: string | null = null;
/** 当前气泡是靠坐标猜出来的禁用控件（指针其实在父元素上） */
let virtual = false;

const DELAY = 260;
const OFFSET = 10;
const PAD = 8;

const clearTimer = () => {
  if (timer !== null) {
    window.clearTimeout(timer);
    timer = null;
  }
};

const TIP_SEL = "[data-tip], [title]";

const isDisabled = (el: HTMLElement) =>
  (el as HTMLButtonElement).disabled === true ||
  el.getAttribute("aria-disabled") === "true" ||
  el.hasAttribute("data-disabled") ||
  el.classList.contains("disabled");

const target = (e: Event) =>
  (e.target as HTMLElement | null)?.closest?.(TIP_SEL) as HTMLElement | null;

/** 禁用的元素不派发事件，只能在指针所在的祖先里按坐标找回来 */
const disabledUnder = (e: Event): HTMLElement | null => {
  const pe = e as PointerEvent;
  const px = pe.clientX;
  const py = pe.clientY;
  if (typeof px !== "number") return null;

  let node = e.target as HTMLElement | null;
  for (let depth = 0; depth < 3 && node; depth += 1, node = node.parentElement) {
    // 大列表容器不必每个都扫，禁用控件总在离指针很近的那两三层里
    if (node.childElementCount > 80) continue;
    const list = node.querySelectorAll?.(
      "[disabled], [aria-disabled='true'], [data-disabled], .disabled",
    );
    if (!list?.length) continue;
    for (const c of Array.from(list).slice(0, 10) as HTMLElement[]) {
      if (!c.getAttribute("data-tip") && !c.getAttribute("title")) continue;
      const r = c.getBoundingClientRect();
      if (px >= r.left && px <= r.right && py >= r.top && py <= r.bottom) return c;
    }
  }
  return null;
};

const show = (el: HTMLElement, loose = false) => {
  // 触发元素可能在提示延迟期间被卸载：不渲染 0,0 的幽灵提示。
  if (!el.isConnected || !el.getClientRects().length) return;
  const tip = el.getAttribute("data-tip") || el.getAttribute("title");
  if (!tip) return;
  current = el;
  virtual = loose;
  disabled.value = isDisabled(el);

  // 原生 title 会再弹一个大气泡，先摘下来，隐藏时还回去
  if (el.hasAttribute("title")) {
    stashedTitle = el.getAttribute("title");
    el.removeAttribute("title");
  }

  const r = el.getBoundingClientRect();
  text.value = translateText(tip);
  const side = el.getAttribute("data-tip-side") || el.getAttribute("data-tip-placement");
  let requested: "top" | "bottom" | "left" | "right" | null =
    side === "top" || side === "bottom" || side === "left" || side === "right"
      ? (side as "top" | "bottom" | "left" | "right")
      : null;
  // 侧边提示至少要有 180px 的可读空间；窄窗口自动落回下方，避免被窗口夹到触发器上。
  if (requested === "left" && r.left < 180) requested = "bottom";
  if (requested === "right" && window.innerWidth - r.right < 180) requested = "bottom";
  place.value = requested ?? (r.top > 46 ? "top" : "bottom");
  // data-tip-wrap 强制折行：备注这类多行文本不靠宽度猜，始终按段落显示。
  wrap.value = el.hasAttribute("data-tip-wrap");
  if (place.value === "left" || place.value === "right") {
    x.value = Math.round(place.value === "left" ? r.left - OFFSET : r.right + OFFSET);
    y.value = Math.round(r.top + r.height / 2);
  } else {
    x.value = Math.round(r.left + r.width / 2);
    y.value = Math.round(place.value === "top" ? r.top - OFFSET : r.bottom + OFFSET);
  }
  visible.value = true;
  clampToViewport();
};

/** 贴边控件（折叠侧栏、右侧图标）会把气泡顶出视口，量完宽度再夹回来 */
const clampToViewport = async () => {
  await nextTick();
  let box = tipEl.value?.getBoundingClientRect();
  if (!box) return;

  // 一行太宽（>420px，约 38 个汉字）才退到折行模式
  const LIMIT = Math.min(420, window.innerWidth - PAD * 2);
  if (box.width > LIMIT && !wrap.value) {
    wrap.value = true;
    await nextTick();
    box = tipEl.value!.getBoundingClientRect();
  }

  // 横向和纵向都夹回视口；贴边控件、底部抽屉里的提示也不能被窗口裁掉。
  const W = window.innerWidth;
  const H = window.innerHeight;
  let dx = 0;
  let dy = 0;
  if (box.left < PAD) dx = PAD - box.left;
  else if (box.right > W - PAD) dx = W - PAD - box.right;
  if (box.top < PAD) dy = PAD - box.top;
  else if (box.bottom > H - PAD) dy = H - PAD - box.bottom;
  if (dx || dy) {
    x.value = Math.round(x.value + dx);
    y.value = Math.round(y.value + dy);
  }
};

const hide = () => {
  visible.value = false;
  virtual = false;
  if (current && stashedTitle !== null) {
    current.setAttribute("title", stashedTitle);
  }
  current = null;
  stashedTitle = null;
};

const onOver = (e: Event) => {
  const el = target(e);
  if (!el) {
    // 指针可能正压在禁用控件上（它自己不派发事件）
    const guess = disabledUnder(e);
    if (!guess) {
      if (!virtual) return;
      clearTimer();
      hide();
      return;
    }
    if (current === guess && visible.value) return;
    clearTimer();
    hide();
    timer = window.setTimeout(() => show(guess, true), DELAY);
    return;
  }

  // 还在同一个控件内部换元素（图标 ↔ 文字）→ 不动
  if (current && (el === current || current.contains(el) || el.contains(current))) return;
  clearTimer();
  hide();
  timer = window.setTimeout(() => show(el), DELAY);
};

const onOut = (e: Event) => {
  const el = target(e);
  if (!el) {
    if (virtual) {
      clearTimer();
      hide();
    }
    return;
  }
  // 指针只是进了这个控件的子元素，不算离开
  const to = (e as PointerEvent).relatedTarget as Node | null;
  if (to && el.contains(to)) return;
  clearTimer();
  hide();
};

const dismiss = () => {
  clearTimer();
  hide();
};

onMounted(() => {
  document.addEventListener("pointerover", onOver, true);
  document.addEventListener("pointerout", onOut, true);
  document.addEventListener("focusin", onOver, true);
  document.addEventListener("focusout", dismiss, true);
  document.addEventListener("pointerdown", dismiss, true);
  window.addEventListener("scroll", dismiss, true);
  window.addEventListener("blur", dismiss);
});

onBeforeUnmount(() => {
  dismiss();
  document.removeEventListener("pointerover", onOver, true);
  document.removeEventListener("pointerout", onOut, true);
  document.removeEventListener("focusin", onOver, true);
  document.removeEventListener("focusout", dismiss, true);
  document.removeEventListener("pointerdown", dismiss, true);
  window.removeEventListener("scroll", dismiss, true);
  window.removeEventListener("blur", dismiss);
});
</script>

<template>
  <Teleport to="body">
    <div
      v-if="visible"
      ref="tipEl"
      class="xtip"
      :class="[`xtip--${place}`, { 'xtip--wrap': wrap }]"
      :style="{ left: x + 'px', top: y + 'px' }"
      role="tooltip"
    >
      <span class="xtip-text">{{ text }}</span>
      <span v-if="disabled" class="xtip-badge">
        <svg width="9" height="9" viewBox="0 0 16 16" aria-hidden="true">
          <path
            d="M5 7V5a3 3 0 0 1 6 0v2M4 7h8v6H4z"
            fill="none"
            stroke="currentColor"
            stroke-width="1.6"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
        {{ translateText("禁用") }}
      </span>
    </div>
  </Teleport>
</template>
