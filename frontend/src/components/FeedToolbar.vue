<script setup lang="ts">
/**
 * 远程清单页的工具栏：搜索 + 排序。
 *
 * 资源推荐与提示词技巧共用。
 *
 * 排序菜单自绘并挂到 body：两个页面的容器都是 overflow:auto，
 * 菜单若留在原地会被滚动容器裁掉；原生 select 虽然不会被裁，
 * 但弹出层由系统绘制，字体与内边距跟页面不一致，字还贴着左边缘。
 * 因此这里用 Teleport + position:fixed，打开时按按钮位置定位。
 */
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { t } from "@/i18n";
import { feedSortOptions, type FeedSort } from "@/lib/feed-sort";

const props = withDefaults(
  defineProps<{
    query: string;
    sort: FeedSort;
    placeholder?: string;
  }>(),
  { placeholder: "" },
);

const emit = defineEmits<{
  (event: "update:query", value: string): void;
  (event: "update:sort", value: FeedSort): void;
}>();

const sortOptions = computed(feedSortOptions);
const placeholderText = computed(() => props.placeholder || t("market.feed_search_placeholder"));
const sortLabel = computed(
  () => sortOptions.value.find((option) => option.value === props.sort)?.label ?? sortOptions.value[0].label,
);

const onQuery = (event: Event) => {
  emit("update:query", (event.target as HTMLInputElement).value);
};

/* ---------- 排序菜单 ---------- */

const MENU_PAD = 8;
const MENU_GAP = 6;

const menuOpen = ref(false);
const triggerEl = ref<HTMLButtonElement | null>(null);
const menuEl = ref<HTMLElement | null>(null);
const menuStyle = ref<Record<string, string>>({});

/** 按按钮位置摆放菜单：右缘对齐，下方放不下就翻到上方，左右夹回视口。 */
const positionMenu = () => {
  const trigger = triggerEl.value;
  const menu = menuEl.value;
  if (!trigger || !menu) return;
  const rect = trigger.getBoundingClientRect();
  const width = menu.offsetWidth;
  const height = menu.offsetHeight;

  let left = rect.right - width;
  left = Math.max(MENU_PAD, Math.min(left, window.innerWidth - width - MENU_PAD));

  let top = rect.bottom + MENU_GAP;
  if (top + height > window.innerHeight - MENU_PAD) {
    top = rect.top - height - MENU_GAP;
  }
  top = Math.max(MENU_PAD, top);

  menuStyle.value = {
    left: `${Math.round(left)}px`,
    top: `${Math.round(top)}px`,
    minWidth: `${Math.round(rect.width)}px`,
  };
};

const openMenu = async () => {
  menuOpen.value = true;
  await nextTick();
  positionMenu();
  menuEl.value?.querySelector<HTMLButtonElement>(".is-active")?.focus();
};

const closeMenu = (restoreFocus = false) => {
  if (!menuOpen.value) return;
  menuOpen.value = false;
  if (restoreFocus) triggerEl.value?.focus();
};

const toggleMenu = () => {
  if (menuOpen.value) closeMenu();
  else void openMenu();
};

const pick = (value: FeedSort) => {
  emit("update:sort", value);
  closeMenu(true);
};

/** 菜单在 body 上，需要自己处理「点外面」与滚动。 */
const onPointerDown = (event: MouseEvent) => {
  const target = event.target as Node;
  if (menuEl.value?.contains(target) || triggerEl.value?.contains(target)) return;
  closeMenu();
};

const onScrollOrResize = () => closeMenu();

const onMenuKeydown = (event: KeyboardEvent) => {
  if (event.key === "Escape") {
    event.stopPropagation();
    closeMenu(true);
    return;
  }
  if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
  event.preventDefault();
  const items = Array.from(menuEl.value?.querySelectorAll<HTMLButtonElement>(".feed-sort-item") ?? []);
  if (!items.length) return;
  const index = items.findIndex((item) => item === document.activeElement);
  const step = event.key === "ArrowDown" ? 1 : -1;
  const next = items[(index + step + items.length) % items.length];
  next?.focus();
};

watch(menuOpen, (open) => {
  if (open) {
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
  <div class="feed-tools">
    <label class="input-wrap feed-search">
      <AppIcon name="search" :size="14" />
      <input
        class="input"
        type="text"
        autocomplete="off"
        :value="query"
        :placeholder="placeholderText"
        :aria-label="placeholderText"
        @input="onQuery"
        @keydown.esc="emit('update:query', '')"
      />
      <button
        v-if="query"
        class="feed-clear"
        type="button"
        :data-tip="$t('market.clear_search')"
        :aria-label="$t('market.clear_search')"
        @click="emit('update:query', '')"
      >
        <AppIcon name="x" :size="12" />
      </button>
    </label>

    <div class="feed-sort" :data-tip="$t('market.sort_by')">
      <button
        ref="triggerEl"
        class="btn sm feed-sort-btn"
        type="button"
        aria-haspopup="listbox"
        :aria-expanded="menuOpen"
        @click="toggleMenu"
        @keydown.down.prevent="openMenu"
      >
        <AppIcon name="sort" :size="14" />
        <span class="feed-sort-label">{{ sortLabel }}</span>
        <AppIcon name="chevronDown" :size="12" class="feed-sort-caret" />
      </button>

      <Teleport to="body">
        <div
          v-if="menuOpen"
          ref="menuEl"
          class="feed-sort-menu"
          role="listbox"
          :aria-label="$t('market.sort_by')"
          :style="menuStyle"
          @keydown="onMenuKeydown"
        >
          <button
            v-for="option in sortOptions"
            :key="option.value"
            class="feed-sort-item"
            :class="{ 'is-active': option.value === sort }"
            type="button"
            role="option"
            :aria-selected="option.value === sort"
            @click="pick(option.value)"
          >
            <span class="feed-sort-check">
              <AppIcon v-if="option.value === sort" name="check" :size="12" />
            </span>
            <span class="feed-sort-text">{{ option.label }}</span>
          </button>
        </div>
      </Teleport>
    </div>
  </div>
</template>

<style scoped>
.feed-tools {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  flex: 1 1 auto;
  min-width: 0;
  flex-wrap: nowrap;
  container-type: inline-size;
}

.feed-search {
  flex: 0 1 240px;
  min-width: 108px;
}

/* 给右侧的清空按钮留位，长关键词不会压到按钮下面 */
.feed-search .input {
  padding-right: 26px;
}

.feed-clear {
  position: absolute;
  right: 4px;
  top: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  padding: 0;
  transform: translateY(-50%);
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--text-3);
  cursor: pointer;
}

.feed-clear:hover {
  background: var(--panel-2);
  color: var(--text);
}

.feed-sort {
  position: relative;
  display: inline-flex;
  flex: none;
}

.feed-sort-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}

.feed-sort-caret {
  color: var(--text-3);
  transition: transform 140ms ease;
}

.feed-sort-btn[aria-expanded="true"] .feed-sort-caret {
  transform: rotate(180deg);
}

/* 菜单挂在 body 上，不能被祖先的 overflow 裁切 */
.feed-sort-menu {
  position: fixed;
  z-index: 500;
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 6px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--panel);
  box-shadow:
    0 14px 30px rgba(16, 18, 22, 0.16),
    0 2px 6px rgba(16, 18, 22, 0.08);
}

.feed-sort-item {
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

.feed-sort-item:hover,
.feed-sort-item:focus-visible {
  background: var(--panel-2);
  color: var(--text);
  outline: none;
}

.feed-sort-item.is-active {
  color: var(--accent);
  font-weight: 600;
}

/* 勾选位固定宽度，未选中的条目文字也与标题对齐 */
.feed-sort-check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 12px;
  flex: none;
}

/* 窄窗：排序收成图标，搜索吃满剩余宽度 */
@container (max-width: 330px) {
  .feed-search {
    flex: 1 1 auto;
    max-width: none;
  }

  .feed-sort-label,
  .feed-sort-caret {
    display: none;
  }
}
</style>