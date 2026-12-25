<script setup lang="ts">
/**
 * 提示词批量修改分类 / 标签弹窗。
 *
 * 只做「批量分类」和「批量增删标签」，不带正文编辑，避免误改内容。
 * 标签按增删指定项处理，不整表覆盖。
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { t } from "@/i18n";
import { UNCATEGORIZED } from "@/lib/categories";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { useUiStore } from "@/stores/ui";
import { batchUpdatePrompts } from "@/services/vault";
import AppIcon from "@/components/AppIcon.vue";

const props = defineProps<{
  open: boolean;
  ids: string[];
  categories: string[];
}>();
const emit = defineEmits<{ close: []; done: [] }>();

const ui = useUiStore();
const panel = ref<HTMLElement | null>(null);
const selectedCategory = ref("");
const customCategory = ref("");
const addTags = ref("");
const removeTags = ref("");
const busy = ref(false);

useFocusTrap(computed(() => props.open), panel, "#prompt-list-layer");

/** 与 usePromptData.categoryLabel 一致：内置 UNCATEGORIZED 展示本地化名称。 */
const categoryLabel = (name: string) => (name === UNCATEGORIZED ? t("prompts.uncategorized") : name);

watch(
  () => props.open,
  (open) => {
    if (open) {
      selectedCategory.value = "";
      customCategory.value = "";
      addTags.value = "";
      removeTags.value = "";
    }
  },
);

const effectiveCategory = computed(() => customCategory.value.trim() || selectedCategory.value);

const splitTags = (raw: string) =>
  raw
    .split(/[,，\s]+/)
    .map((s) => s.trim())
    .filter(Boolean);

const canSubmit = computed(
  () =>
    !busy.value &&
    props.ids.length > 0 &&
    (effectiveCategory.value !== "" || splitTags(addTags.value).length > 0 || splitTags(removeTags.value).length > 0),
);

const close = () => emit("close");

const submit = async () => {
  if (!canSubmit.value) return;
  busy.value = true;
  try {
    const res = await batchUpdatePrompts({
      ids: props.ids,
      category: effectiveCategory.value,
      addTags: splitTags(addTags.value),
      removeTags: splitTags(removeTags.value),
    });
    if (!res) {
      ui.toast(t("prompts.batch_failed"), "warn");
      return;
    }
    const fails = Object.keys(res.failed || {}).length;
    ui.toast(
      t("prompts.batch_done", { updated: res.updated, failed: fails }),
      fails > 0 ? "warn" : "ok",
    );
    emit("done");
    close();
  } finally {
    busy.value = false;
  }
};

const onKey = (event: KeyboardEvent) => {
  if (event.key === "Escape" && props.open) {
    // 捕获阶段截断：只关本弹窗，不让抽屉的全局 Escape 监听连带关闭抽屉。
    event.preventDefault();
    event.stopImmediatePropagation();
    close();
  }
};

onMounted(() => window.addEventListener("keydown", onKey, true));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey, true));
</script>

<template>
  <Teleport v-if="open" to="#prompt-list-layer">
    <div class="overlay prompt-overlay batch-overlay" role="presentation" @click.self="close">
      <div
        ref="panel"
        class="modal batch-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="batch-title"
        tabindex="-1"
      >
        <div class="batch-head">
          <div class="batch-ico"><AppIcon name="layers" :size="15" /></div>
          <div class="batch-copy">
            <h3 id="batch-title">{{ $t("prompts.batch_title") }}</h3>
            <p>{{ $t("prompts.batch_desc", { count: ids.length }) }}</p>
          </div>
          <button
            class="icon-btn sm"
            type="button"
            :data-tip="$t('dialog.cancel')"
            :aria-label="$t('dialog.cancel')"
            @click="close"
          >
            <AppIcon name="x" :size="14" />
          </button>
        </div>

        <div class="batch-body">
          <div class="batch-field">
            <span>{{ $t("prompts.batch_category") }}</span>
            <select v-model="selectedCategory" class="input">
              <option value="">{{ $t("prompts.batch_keep_category") }}</option>
              <option v-for="c in categories" :key="c" :value="c">{{ categoryLabel(c) }}</option>
            </select>
            <input
              v-model="customCategory"
              class="input"
              :placeholder="$t('prompts.batch_category_placeholder')"
            />
            <small>{{ $t("prompts.batch_new_category_hint") }}</small>
          </div>

          <label class="batch-field">
            <span>{{ $t("prompts.batch_add_tags") }}</span>
            <input
              v-model="addTags"
              class="input"
              :placeholder="$t('prompts.batch_tags_placeholder')"
            />
          </label>

          <label class="batch-field">
            <span>{{ $t("prompts.batch_remove_tags") }}</span>
            <input
              v-model="removeTags"
              class="input"
              :placeholder="$t('prompts.batch_tags_placeholder')"
            />
          </label>
          <p class="batch-note">{{ $t("prompts.batch_tag_note") }}</p>
        </div>

        <div class="modal-foot batch-foot">
          <button class="btn" type="button" @click="close">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" :disabled="!canSubmit" @click="submit">
            {{ busy ? $t("prompts.batch_running") : $t("prompts.batch_apply") }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
/* 局部 z-index 阶梯：收件箱 40 < 批量修改 50（高于多选提示） */
.batch-overlay {
  z-index: 50;
}

.batch-modal {
  width: min(460px, 100%);
  max-width: 100%;
  max-height: calc(100% - 24px);
  margin-top: 0;
}

.batch-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  padding: 16px 16px 8px;
}

.batch-ico {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  display: grid;
  place-items: center;
  flex: none;
  color: var(--accent);
  background: var(--accent-soft);
}

.batch-copy {
  flex: 1;
  min-width: 0;
}

.batch-copy h3 {
  font-size: 13.5px;
  font-weight: 650;
}

.batch-copy p {
  margin-top: 3px;
  font-size: 10.5px;
  color: var(--text-3);
}

.batch-body {
  padding: 6px 16px 0;
  display: grid;
  gap: 12px;
}

.batch-field {
  display: grid;
  gap: 5px;
  font-size: 11px;
}

.batch-field > span {
  font-weight: 550;
  color: var(--text-2);
}

.batch-field small {
  font-size: 10px;
  color: var(--text-3);
}

.batch-note {
  font-size: 10px;
  line-height: 1.5;
  color: var(--text-3);
  margin: 0;
}

.batch-foot {
  margin-top: 14px;
}
</style>
