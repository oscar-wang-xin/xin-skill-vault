<script setup lang="ts">
import { computed, ref, watch } from "vue";
import AppIcon from "@/components/AppIcon.vue";
import { marketNote, setMarketNote } from "@/lib/market-favorites";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { openExternalWithToast } from "@/lib/external-link";
import { tagOf } from "@/lib/tags";
import type { MarketItem } from "@/lib/types";
import { useUiStore } from "@/stores/ui";

const ui = useUiStore();

const props = defineProps<{
  item: MarketItem;
  installed: boolean;
  /** 技能库里已有同 slug 的条目（不管来源）：安装按钮改成禁用的「已安装」。 */
  inVault?: boolean;
  version: string;
  updatable: boolean;
  favorite?: boolean;
  busy?: boolean;
  /** 已排入更新队列，等待前一条完成 */
  queued?: boolean;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "install"): void;
  (e: "update"): void;
  (e: "uninstall"): void;
  (e: "favorite"): void;
  (e: "note-change"): void;
  (e: "open-library"): void;
}>();

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => true), modalEl);

/** 备注草稿；打开弹窗或切换条目时从本地读回已保存的内容。 */
const noteDraft = ref(marketNote(props.item.id));
const noteSaved = ref(true);

watch(
  () => props.item.id,
  (id) => {
    noteDraft.value = marketNote(id);
    noteSaved.value = true;
  },
);

const onNoteInput = () => {
  noteSaved.value = noteDraft.value.trim() === marketNote(props.item.id);
};

const saveNote = () => {
  setMarketNote(props.item.id, noteDraft.value);
  noteDraft.value = marketNote(props.item.id);
  noteSaved.value = true;
  emit("note-change");
};

const clearNote = () => {
  setMarketNote(props.item.id, "");
  noteDraft.value = "";
  noteSaved.value = true;
  emit("note-change");
};

const starText = computed(() => {
  const value = props.item.stars || 0;
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1).replace(/\.0$/, "")}M`;
  if (value >= 1_000) return `${(value / 1_000).toFixed(1).replace(/\.0$/, "")}K`;
  return String(value);
});

const repoURL = computed(() => (props.item.repo ? `https://github.com/${props.item.repo}` : ""));
const detailURL = computed(() => props.item.homepage || "");
/**
 * 主页 / 仓库链接：注册表里写成 `http://` 的条目会被协议校验拦下，
 * 以前这里连返回值都不看，点了毫无反应；现在拦下时给出明确文案与地址。
 */
const openURL = async (url: string) => {
  if (!url) return;
  await openExternalWithToast(url, (text, tone) => ui.toast(text, tone ?? "warn"));
};
</script>

<template>
  <Teleport to="body">
    <div class="overlay mk-detail-overlay" @click.self="emit('close')">
      <article ref="modalEl" tabindex="-1" class="modal mk-detail" role="dialog" aria-modal="true" :aria-label="$t('market.detail_aria', { name: item.name })">
        <header class="modal-head mk-detail-head">
          <div class="mk-detail-title">
            <span class="mk-detail-ico">{{ item.icon }}</span>
            <div class="mk-detail-heading">
              <div class="mk-detail-name-row">
                <h3>{{ item.name }}</h3>
                <span v-if="item.official" class="badge soft">{{ $t("market.official") }}</span>
                <span v-if="installed || inVault" class="badge accent">{{ $t("market.installed") }}</span>
                <span v-if="updatable" class="badge soft">{{ $t("market.update_available") }}</span>
              </div>
              <p>{{ item.author }} · {{ item.source }}<span v-if="version && version !== '—'"> · v{{ version }}</span></p>
            </div>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('market.close_details')" :aria-label="$t('market.close_details')" @click="emit('close')">
            <AppIcon name="x" :size="16" />
          </button>
        </header>

        <div class="modal-body mk-detail-body">
          <div class="mk-detail-stats">
            <span><AppIcon name="download" :size="12" /> {{ $t("market.installs_count", { count: item.installs }) }}</span>
            <span v-if="item.stars">{{ $t("market.rating", { rating: starText }) }}</span>
            <span class="mk-detail-source">{{ item.source }}</span>
          </div>

          <p class="mk-detail-desc">{{ item.desc || $t("market.no_description") }}</p>

          <div v-if="item.tags?.length" class="mk-detail-tags">
            <span
              v-for="tag in item.tags"
              :key="tag"
              class="tag"
              :style="{ '--tag-c': tagOf(tag).color }"
            >{{ tagOf(tag).name }}</span>
          </div>

          <div v-if="repoURL || detailURL" class="mk-detail-links">
            <button v-if="detailURL" class="mk-detail-link" type="button" @click="openURL(detailURL)">
              <AppIcon name="link" :size="12" /> {{ $t("market.skills_sh_page") }}
            </button>
            <button v-if="repoURL" class="mk-detail-link" type="button" @click="openURL(repoURL)">
              <AppIcon name="git" :size="12" /> {{ $t("market.source_repository") }}
            </button>
          </div>
        </div>

        <!-- 备注：单行紧凑，只占底部操作栏上方一行 -->
        <section class="mk-note">
          <span class="mk-note-label">{{ $t("market.note") }}</span>
          <div class="mk-note-field">
            <input
              v-model="noteDraft"
              class="input mk-note-input"
              :class="{ dirty: !noteSaved }"
              type="text"
              :placeholder="$t('market.jot_something_down_such_as_when_to_use_it_or_what_to_watch_for_b')"
              :aria-label="$t('market.note')"
              @input="onNoteInput"
              @keydown.enter="noteSaved || saveNote()"
            />
            <!-- 浮动标签：不占布局空间，也不压住输入的文字 -->
            <span v-if="!noteSaved" class="mk-note-dirty">{{ $t("market.unsaved") }}</span>
          </div>
          <button
            class="btn sm mk-note-btn"
            type="button"
            :data-tip="$t('market.clear_note')"
            :aria-label="$t('market.clear_note')"
            :disabled="!noteDraft"
            @click="clearNote"
          >
            <AppIcon name="x" :size="13" />
          </button>
          <button
            class="btn sm primary mk-note-btn"
            type="button"
            :data-tip="$t('market.save_note')"
            :aria-label="$t('market.save_note')"
            :disabled="noteSaved"
            @click="saveNote"
          >
            <AppIcon name="check" :size="13" />
          </button>
        </section>

        <footer class="modal-foot mk-detail-foot">
          <button class="btn" type="button" :disabled="busy" @click="emit('close')">{{ $t("market.close") }}</button>
          <div class="grow"></div>
          <button v-if="installed || inVault" class="btn" type="button" :disabled="busy" @click="emit('open-library')">
            {{ $t("market.view_in_skill_library") }}
          </button>
          <button v-if="installed && !updatable" class="btn" type="button" :disabled="busy" @click="emit('update')">
            {{ busy ? $t("market.processing") : $t("market.refetch") }}
          </button>
          <button v-if="updatable" class="btn primary" type="button" :disabled="busy || queued" @click="emit('update')">
            {{ busy ? $t("market.updating") : queued ? $t("market.update_queued_label") : $t("market.update") }}
          </button>
          <button
            class="btn mk-detail-fav"
            :class="{ on: favorite }"
            type="button"
            :aria-pressed="!!favorite"
            :data-tip="favorite ? $t('market.favorited_click_remove') : $t('market.favorite_this')"
            @click="emit('favorite')"
          >
            <AppIcon name="star" :size="13" /> {{ favorite ? $t("market.unfavorite") : $t("market.favorite") }}
          </button>
          <button v-if="!inVault" class="btn primary mk-detail-install" type="button" :disabled="busy" @click="emit('install')">
            <AppIcon name="inbox" :size="13" /> {{ busy ? $t("market.installing") : $t("market.install_to_vault") }}
          </button>
          <button v-if="installed || inVault" class="btn danger" type="button" :disabled="busy" @click="emit('uninstall')">
            {{ $t("market.uninstall") }}
          </button>
        </footer>
      </article>
    </div>
  </Teleport>
</template>

<style scoped>
.mk-detail-overlay { z-index: 80; }
.mk-detail {
  width: min(560px, calc(100vw - 32px));
  max-height: min(680px, calc(100vh - 40px));
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.mk-detail-head { align-items: flex-start; }
.mk-detail-title { display: flex; gap: 11px; align-items: center; min-width: 0; }
.mk-detail-ico {
  display: grid; width: 40px; height: 40px; place-items: center;
  flex: none; border-radius: 11px; background: var(--panel-2); font-size: 22px;
}
.mk-detail-heading { min-width: 0; }
.mk-detail-name-row { display: flex; align-items: center; gap: 7px; flex-wrap: wrap; }
.mk-detail-name-row h3 { margin: 0; font-size: 15px; }
.mk-detail-heading p { margin: 3px 0 0; color: var(--text-3); font-size: 11px; }
.mk-detail-body { overflow: auto; }
.mk-detail-stats {
  display: flex; align-items: center; gap: 12px; flex-wrap: wrap;
  padding-bottom: 12px; border-bottom: 1px solid var(--border-soft);
  color: var(--text-4); font-size: 11px;
}
.mk-detail-stats span { display: inline-flex; align-items: center; gap: 4px; }
.mk-detail-stats .mk-detail-source { margin-left: auto; color: var(--text-4); }
.mk-detail-desc {
  margin: 14px 0 0; color: var(--text-2); font-size: 12.5px; line-height: 1.75;
  white-space: pre-wrap; word-break: break-word;
}
.mk-detail-tags { display: flex; flex-wrap: wrap; gap: 5px; margin-top: 14px; }
.mk-detail-links { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 16px; }
.mk-detail-link {
  display: inline-flex; align-items: center; gap: 5px;
  padding: 5px 9px; border: 1px solid var(--border); border-radius: 7px;
  color: var(--text-3); background: var(--panel); font-size: 10.5px;
}
.mk-detail-link:hover { color: var(--accent); border-color: var(--accent); background: var(--accent-soft); }
.mk-detail-foot { flex-wrap: wrap; }
.mk-detail-foot .btn.danger { color: var(--danger); }

/* 备注只占一行：标签 + 输入框 + 两个图标按钮，任何宽度都不折行 */
.mk-note {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  /* 上下对称，输入框才会垂直居中 */
  padding: 9px 16px;
  /* 分隔线用内阴影画：border 会占掉 1px 盒模型，让上下留白差 1px */
  box-shadow: inset 0 1px 0 var(--border-soft);
  background: color-mix(in oklab, var(--panel-2) 62%, transparent);
  flex-wrap: nowrap;
  white-space: nowrap;
}

/* 输入框 + 浮动的「未保存」，后者不参与布局 */
.mk-note-field {
  position: relative;
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
}

/* 浮动在输入框右上角，靠右留白避开光标与文字 */
.mk-note-dirty {
  position: absolute;
  top: 50%;
  right: 8px;
  transform: translateY(-50%);
  padding: 0 5px;
  border-radius: 4px;
  background: var(--accent-soft);
  color: var(--accent);
  font-size: 9.5px;
  line-height: 15px;
  pointer-events: none;
}

.mk-note-label {
  flex: none;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--text-2);
}

/* 单行输入框：宽度随剩余空间伸缩，永不换行 */
.mk-note-input {
  flex: 1 1 auto;
  min-width: 0;
  height: 26px;
  padding: 0 9px;
  font-size: 12px;
  line-height: 26px;
}

/* 显示「未保存」时右侧多让出空间，文字不会被浮标压住 */
.mk-note-input.dirty {
  padding-right: 62px;
}

.mk-note-input::placeholder {
  overflow: hidden;
  text-overflow: ellipsis;
}

.mk-note-btn {
  flex: none;
  width: 26px;
  height: 26px;
  padding: 0;
  gap: 0;
  justify-content: center;
}

/* 安装：图标 + 文字，和同排的收藏按钮对齐 */
.mk-detail-install {
  gap: 5px;
}

/* 收藏：与「安装到技能库」并排的次要按钮 */
.mk-detail-fav {
  gap: 4px;
  color: var(--text-2);
}

.mk-detail-fav :deep(svg) {
  color: var(--text-4);
}

.mk-detail-fav.on {
  color: var(--accent);
  border-color: color-mix(in oklab, var(--accent) 30%, var(--border));
  background: var(--accent-soft);
}

.mk-detail-fav.on :deep(svg) {
  color: var(--accent);
  fill: currentColor;
}
</style>
