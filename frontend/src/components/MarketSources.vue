<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 市场源管理：skills.sh 为内置来源，启停、删除自定义来源，以及添加自定义来源。
 * 真实同步状态由后端请求更新，这里不再保留演示用的在线/离线开关。
 */
import { computed, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";
import type { MarketSource } from "@/lib/types";
import { isBuiltinMarketSource } from "@/lib/market-sources";

export type { MarketSource };

/** 后端用来表示「还没同步过」的规范值；界面显示时才翻译。 */
const NOT_SYNCED = "尚未同步";

const props = defineProps<{
  open: boolean;
  sources: MarketSource[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "change", next: MarketSource[]): void;
}>();

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => props.open), modalEl);

const draftName = ref("");
const draftUrl = ref("");
const draftError = ref("");

const patch = (next: MarketSource[]) => {
  emit("change", next.map((source, index) => ({ ...source, priority: index + 1 })));
};

const toggle = (id: string) =>
  patch(props.sources.map((source) => (source.id === id ? { ...source, enabled: !source.enabled } : source)));

const remove = (id: string) => {
  const source = props.sources.find((item) => item.id === id);
  if (!source || isBuiltinMarketSource(source)) return;
  patch(props.sources.filter((item) => item.id !== id));
};

const add = () => {
  const url = draftUrl.value.trim();
  if (!url) {
    draftError.value = t("market.enter_the_index_url");
    return;
  }
  if (!/^https?:\/\//i.test(url)) {
    draftError.value = t("market.the_url_must_start_with_http_s");
    return;
  }
  if (props.sources.some((source) => source.url === url)) {
    draftError.value = t("market.this_source_already_exists");
    return;
  }
  let name = draftName.value.trim();
  if (!name) {
    try {
      name = new URL(url).hostname;
    } catch {
      name = t("market.custom_markets");
    }
  }
  draftError.value = "";
  patch([
    ...props.sources,
    {
      id: `custom-${Date.now()}`,
      name,
      url,
      kind: url.includes("skills.sh") ? "skills.sh" : "json",
      enabled: true,
      priority: props.sources.length + 1,
      lastSync: t("market.not_yet_synchronized"),
    },
  ]);
  draftName.value = "";
  draftUrl.value = "";
};
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="overlay" @click.self="emit('close')">
      <div ref="modalEl" tabindex="-1" class="modal mk-src" role="dialog" aria-modal="true" :aria-label="$t('market.manage_market_feeds')">
        <div class="modal-head">
          <div>
            <h3>{{ $t("market.market_source") }}</h3>
            <p>{{ $t("market.source_summary", { count: sources.length }) }}</p>
          </div>
          <button class="icon-btn sm" type="button" :data-tip="$t('market.close')" :aria-label="$t('market.close')" @click="emit('close')">
            <AppIcon name="x" :size="15" />
          </button>
        </div>

        <div class="modal-body">
          <div class="src-list">
            <div v-for="source in sources" :key="source.id" class="src-row" :class="{ off: !source.enabled }">
              <button
                class="src-dot"
                type="button"
                :class="{ on: source.enabled }"
                :data-tip="source.enabled ? $t('market.enabled_disable_hint') : $t('market.disabled_enable_hint')"
                :aria-label="source.enabled ? $t('market.enabled_disable_hint') : $t('market.disabled_enable_hint')"
                @click="toggle(source.id)"
              >
                <AppIcon :name="source.enabled ? 'check' : 'x'" :size="9" />
              </button>

              <div class="src-main">
                <div class="src-name">
                  {{ source.name }}
                  <span class="badge outline">{{ isBuiltinMarketSource(source) ? $t("market.builtin") : source.kind === "skills.sh" ? "skills.sh" : $t("market.static_json") }}</span>
                </div>
                <div class="src-url mono">{{ source.url }}</div>
                <div v-if="source.note || source.lastSync !== NOT_SYNCED" class="src-note">{{ source.note || (source.lastSync === NOT_SYNCED ? $t("market.not_synced") : $t("market.last_sync", { time: source.lastSync })) }}</div>
              </div>

              <button
                v-if="!isBuiltinMarketSource(source)"
                class="icon-btn sm"
                type="button"
                :data-tip="$t('market.remove_source_the_installed_skills_are_retained_only_the_update_')"
                :aria-label="$t('market.remove_source')"
                @click="remove(source.id)"
              >
                <AppIcon name="trash" :size="13" />
              </button>
            </div>
          </div>

          <details class="src-custom">
            <summary>{{ $t("market.add_custom_source") }}</summary>
            <div class="src-add">
              <input v-model="draftName" class="input" :placeholder="$t('market.name_optional')" />
              <input v-model="draftUrl" class="input mono" placeholder="https://example.com/skills.json" />
              <button class="btn" type="button" @click="add">
                <AppIcon name="plus" :size="13" /> {{ $t("market.add") }}
              </button>
            </div>
            <p v-if="draftError" class="src-err">{{ draftError }}</p>
          </details>
        </div>

        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn primary" type="button" @click="emit('close')">{{ $t("market.complete") }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.mk-src {
  width: min(580px, calc(100vw - 32px));
}

.src-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.src-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 10px;
  border: 1px solid var(--border-soft);
  border-radius: 8px;
  background: var(--panel);
}

.src-row.off {
  opacity: 0.55;
}

.src-dot {
  flex: none;
  width: 18px;
  height: 18px;
  display: grid;
  place-items: center;
  border-radius: 5px;
  border: 1px solid var(--border);
  background: var(--panel-2);
  color: var(--text-3);
}

.src-dot.on {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}

.src-main {
  flex: 1;
  min-width: 0;
}

.src-name {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 550;
}

.src-url {
  font-size: 10.5px;
  color: var(--text-4);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.src-note {
  color: var(--text-4);
  font-size: 10px;
  margin-top: 1px;
}

.src-custom {
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px solid var(--border-soft);
}

.src-custom summary {
  cursor: pointer;
  color: var(--text-3);
  font-size: 10.5px;
  user-select: none;
}

.src-add {
  display: flex;
  gap: 6px;
  margin-top: 9px;
}

.src-add .input {
  height: 30px;
}

.src-add .input:first-child {
  width: 126px;
  flex: none;
}

.src-add .input:nth-child(2) {
  flex: 1;
  min-width: 0;
}

.src-err {
  margin: 6px 0 0;
  color: var(--danger);
  font-size: 10.5px;
}
</style>
