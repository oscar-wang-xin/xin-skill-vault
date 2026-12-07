<script setup lang="ts">
/**
 * 市场源管理：skills.sh 为内置来源，启停、删除自定义来源，以及添加自定义来源。
 * 真实同步状态由后端请求更新，这里不再保留演示用的在线/离线开关。
 */
import { ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import type { MarketSource } from "@/lib/types";
import { isBuiltinMarketSource } from "@/lib/market-sources";

export type { MarketSource };

const props = defineProps<{
  open: boolean;
  sources: MarketSource[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "change", next: MarketSource[]): void;
}>();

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
    draftError.value = "请填写索引地址";
    return;
  }
  if (!/^https?:\/\//i.test(url)) {
    draftError.value = "地址要以 http(s):// 开头";
    return;
  }
  if (props.sources.some((source) => source.url === url)) {
    draftError.value = "这个来源已经存在";
    return;
  }
  let name = draftName.value.trim();
  if (!name) {
    try {
      name = new URL(url).hostname;
    } catch {
      name = "自定义市场";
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
      lastSync: "尚未同步",
    },
  ]);
  draftName.value = "";
  draftUrl.value = "";
};
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="overlay" @click.self="emit('close')">
      <div class="modal mk-src" role="dialog" aria-modal="true" aria-label="管理市场源">
        <div class="modal-head">
          <div>
            <h3>市场源</h3>
            <p>{{ sources.length }} 个来源 · skills.sh 内置 · 启动优先本地缓存</p>
          </div>
          <button class="icon-btn sm" type="button" data-tip="关闭" aria-label="关闭" @click="emit('close')">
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
                :data-tip="source.enabled ? '已启用，点击停用' : '已停用，点击启用'"
                :aria-label="source.enabled ? '已启用，点击停用' : '已停用，点击启用'"
                @click="toggle(source.id)"
              >
                <AppIcon :name="source.enabled ? 'check' : 'x'" :size="9" />
              </button>

              <div class="src-main">
                <div class="src-name">
                  {{ source.name }}
                  <span class="badge outline">{{ isBuiltinMarketSource(source) ? "内置" : source.kind === "skills.sh" ? "skills.sh" : "静态 JSON" }}</span>
                </div>
                <div class="src-url mono">{{ source.url }}</div>
                <div v-if="source.note || source.lastSync !== '尚未同步'" class="src-note">{{ source.note || `上次同步 ${source.lastSync}` }}</div>
              </div>

              <button
                v-if="!isBuiltinMarketSource(source)"
                class="icon-btn sm"
                type="button"
                data-tip="移除来源：已装技能保留，只失去更新来源"
                aria-label="移除来源"
                @click="remove(source.id)"
              >
                <AppIcon name="trash" :size="13" />
              </button>
            </div>
          </div>

          <details class="src-custom">
            <summary>添加自定义来源</summary>
            <div class="src-add">
              <input v-model="draftName" class="input" placeholder="名称（可选）" />
              <input v-model="draftUrl" class="input mono" placeholder="https://example.com/skills.json" />
              <button class="btn" type="button" @click="add">
                <AppIcon name="plus" :size="13" /> 添加
              </button>
            </div>
            <p v-if="draftError" class="src-err">{{ draftError }}</p>
          </details>
        </div>

        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn primary" type="button" @click="emit('close')">完成</button>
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
