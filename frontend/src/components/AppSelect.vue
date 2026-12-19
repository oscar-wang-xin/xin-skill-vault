<script setup lang="ts">
/**
 * 自绘下拉选择（替代原生 <select>）。
 *
 * 原生 select 的弹出层由系统绘制：样式跟页面不一致，而且会被弹窗的
 * overflow: hidden 裁掉。这里把菜单 Teleport 到 body 用 position: fixed 定位，
 * 按触发按钮的位置摆放——下方放不下就翻到上方，左右夹回视口。
 */
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";

export interface SelectOption {
  value: string;
  label: string;
}

const props = withDefaults(
  defineProps<{
    modelValue: string;
    options: SelectOption[];
    ariaLabel?: string;
    disabled?: boolean;
  }>(),
  { ariaLabel: "", disabled: false },
);

const emit = defineEmits<{ (event: "update:modelValue", value: string): void }>();

const MENU_PAD = 8;
const MENU_GAP = 6;

const open = ref(false);
const triggerEl = ref<HTMLButtonElement | null>(null);
const menuEl = ref<HTMLElement | null>(null);
const menuStyle = ref<Record<string, string>>({});

const selectedLabel = computed(
  () => props.options.find((option) => option.value === props.modelValue)?.label ?? props.options[0]?.label ?? "",
);

/** 按按钮位置摆放菜单：与按钮等宽（按菜单自己的宽度取大），下方放不下就翻到上方。 */
const positionMenu = () => {
  const trigger = triggerEl.value;
  const menu = menuEl.value;
  if (!trigger || !menu) return;
  const rect = trigger.getBoundingClientRect();
  const width = Math.max(menu.offsetWidth, rect.width);
  const height = menu.offsetHeight;

  let left = rect.left;
  if (left + width > window.innerWidth - MENU_PAD) left = window.innerWidth - width - MENU_PAD;
  left = Math.max(MENU_PAD, left);

  let top = rect.bottom + MENU_GAP;
  if (top + height > window.innerHeight - MENU_PAD) top = rect.top - height - MENU_GAP;
  top = Math.max(MENU_PAD, top);

  menuStyle.value = {
    left: `${left}px`,
    top: `${top}px`,
    minWidth: `${rect.width}px`,
  };
};

const close = (refocus = false) => {
  open.value = false;
  if (refocus) triggerEl.value?.focus();
};

const toggle = async () => {
  if (props.disabled) return;
  if (open.value) {
    close();
    return;
  }
  open.value = true;
  await nextTick();
  positionMenu();
  // 打开后把焦点放到当前选中的那一项（没有选中的就第一项）
  const items = Array.from(menuEl.value?.querySelectorAll<HTMLButtonElement>(".app-select-item") ?? []);
  const active = items.find((item) => item.classList.contains("is-active")) ?? items[0];
  active?.focus();
};

const pick = (value: string) => {
  emit("update:modelValue", value);
  close(true);
};

/** 菜单在 body 上，需要自己处理「点外面」与滚动。 */
const onPointerDown = (event: MouseEvent) => {
  const target = event.target as Node;
  if (menuEl.value?.contains(target) || triggerEl.value?.contains(target)) return;
  close();
};

const onScrollOrResize = () => close();

const onMenuKeydown = (event: KeyboardEvent) => {
  if (event.key === "Escape") {
    event.stopPropagation();
    close(true);
    return;
  }
  if (event.key === "Tab") {
    // 菜单挂在 body 上、不在弹窗的焦点陷阱里：Tab 把焦点交还给弹窗（陷阱会拉回容器），菜单自己收起。
    close();
    return;
  }
  if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
  event.preventDefault();
  const items = Array.from(menuEl.value?.querySelectorAll<HTMLButtonElement>(".app-select-item") ?? []);
  if (!items.length) return;
  const index = items.findIndex((item) => item === document.activeElement);
  const step = event.key === "ArrowDown" ? 1 : -1;
  const nextIndex = index < 0 ? (step === 1 ? 0 : items.length - 1) : (index + step + items.length) % items.length;
  items[nextIndex]?.focus();
};

watch(open, (isOpen) => {
  if (isOpen) {
    document.addEventListener("mousedown", onPointerDown);
    window.addEventListener("resize", onScrollOrResize);
    window.addEventListener("scroll", onScrollOrResize, true);
  } else {
    document.removeEventListener("mousedown", onPointerDown);
    window.removeEventListener("resize", onScrollOrResize);
    window.removeEventListener("scroll", onScrollOrResize, true);
  }
});

onBeforeUnmount(() => {
  document.removeEventListener("mousedown", onPointerDown);
  window.removeEventListener("resize", onScrollOrResize);
  window.removeEventListener("scroll", onScrollOrResize, true);
});
</script>

<template>
  <div class="app-select">
    <button
      ref="triggerEl"
      class="app-select-btn"
      type="button"
      aria-haspopup="listbox"
      :aria-expanded="open"
      :aria-label="ariaLabel || undefined"
      :disabled="disabled"
      @click="toggle"
      @keydown.down.prevent="!open && toggle()"
      @keydown.up.prevent="!open && toggle()"
    >
      <span class="app-select-label">{{ selectedLabel }}</span>
      <AppIcon name="chevronDown" :size="12" class="app-select-caret" />
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        ref="menuEl"
        class="app-select-menu"
        role="listbox"
        :aria-label="ariaLabel || undefined"
        :style="menuStyle"
        @keydown="onMenuKeydown"
      >
        <button
          v-for="option in options"
          :key="option.value"
          class="app-select-item"
          :class="{ 'is-active': option.value === modelValue }"
          type="button"
          role="option"
          :aria-selected="option.value === modelValue"
          @click="pick(option.value)"
        >
          <span class="app-select-check">
            <AppIcon v-if="option.value === modelValue" name="check" :size="12" />
          </span>
          <span class="app-select-text">{{ option.label }}</span>
        </button>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.app-select {
  position: relative;
  display: block;
}

.app-select-btn {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  height: 30px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--panel);
  color: var(--text);
  font-size: 12.5px;
  text-align: left;
  cursor: pointer;
  transition:
    border-color var(--dur) var(--ease),
    box-shadow var(--dur) var(--ease);
}

.app-select-btn:hover:not(:disabled) {
  border-color: var(--text-4);
}

.app-select-btn:focus-visible {
  outline: none;
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--ring);
}

.app-select-btn[aria-expanded="true"] {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--ring);
}

.app-select-btn:disabled {
  opacity: 0.55;
  cursor: default;
}

.app-select-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.app-select-caret {
  flex: none;
  color: var(--text-3);
  transition: transform 140ms ease;
}

.app-select-btn[aria-expanded="true"] .app-select-caret {
  transform: rotate(180deg);
}

/* 菜单挂在 body 上，不能被祖先的 overflow 裁切 */
.app-select-menu {
  position: fixed;
  z-index: 500;
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-height: 260px;
  overflow: auto;
  padding: 6px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--panel);
  box-shadow:
    0 14px 30px rgba(16, 18, 22, 0.16),
    0 2px 6px rgba(16, 18, 22, 0.08);
}

.app-select-item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 7px 12px 7px 9px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--text-2);
  font-family: var(--font);
  font-size: 11.5px;
  line-height: 1.4;
  text-align: left;
  white-space: nowrap;
  cursor: pointer;
}

.app-select-item:hover,
.app-select-item:focus-visible {
  background: var(--panel-2);
  color: var(--text);
  outline: none;
}

.app-select-item.is-active {
  color: var(--accent);
  font-weight: 600;
}

/* 勾选位固定宽度，未选中的条目文字也与标题对齐 */
.app-select-check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 12px;
  flex: none;
}
</style>
