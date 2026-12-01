<script setup lang="ts">
import { computed } from "vue";
import AppIcon from "@/components/AppIcon.vue";
import { tagOf } from "@/lib/tags";
import type { MarketItem } from "@/lib/types";
import { openExternalURL } from "@/services/vault";

const props = defineProps<{
  item: MarketItem;
  installed: boolean;
  version: string;
  updatable: boolean;
  busy?: boolean;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "install"): void;
  (e: "update"): void;
  (e: "uninstall"): void;
  (e: "open-library"): void;
}>();

const starText = computed(() => {
  const value = props.item.stars || 0;
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1).replace(/\.0$/, "")}M`;
  if (value >= 1_000) return `${(value / 1_000).toFixed(1).replace(/\.0$/, "")}K`;
  return String(value);
});

const repoURL = computed(() => (props.item.repo ? `https://github.com/${props.item.repo}` : ""));
const detailURL = computed(() => props.item.homepage || "");
const openURL = async (url: string) => {
  if (url) await openExternalURL(url);
};
</script>

<template>
  <Teleport to="body">
    <div class="overlay mk-detail-overlay" @click.self="emit('close')">
      <article class="modal mk-detail" role="dialog" aria-modal="true" :aria-label="`${item.name} 详情`">
        <header class="modal-head mk-detail-head">
          <div class="mk-detail-title">
            <span class="mk-detail-ico">{{ item.icon }}</span>
            <div class="mk-detail-heading">
              <div class="mk-detail-name-row">
                <h3>{{ item.name }}</h3>
                <span v-if="item.official" class="badge soft">官方</span>
                <span v-if="installed" class="badge accent">已安装</span>
                <span v-if="updatable" class="badge soft">有更新</span>
              </div>
              <p>{{ item.author }} · {{ item.source }}<span v-if="version && version !== '—'"> · v{{ version }}</span></p>
            </div>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭详情" aria-label="关闭详情" @click="emit('close')">
            <AppIcon name="x" :size="16" />
          </button>
        </header>

        <div class="modal-body mk-detail-body">
          <div class="mk-detail-stats">
            <span><AppIcon name="download" :size="12" /> {{ item.installs }} 次安装</span>
            <span v-if="item.stars">好评 ★ {{ starText }}</span>
            <span class="mk-detail-source">{{ item.source }}</span>
          </div>

          <p class="mk-detail-desc">{{ item.desc || "暂无简介" }}</p>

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
              <AppIcon name="link" :size="12" /> skills.sh 页面
            </button>
            <button v-if="repoURL" class="mk-detail-link" type="button" @click="openURL(repoURL)">
              <AppIcon name="git" :size="12" /> 源仓库
            </button>
          </div>
        </div>

        <footer class="modal-foot mk-detail-foot">
          <button class="btn" type="button" :disabled="busy" @click="emit('close')">关闭</button>
          <div class="grow"></div>
          <button v-if="installed" class="btn" type="button" :disabled="busy" @click="emit('open-library')">
            在技能库查看
          </button>
          <button v-if="installed && !updatable" class="btn" type="button" :disabled="busy" @click="emit('update')">
            {{ busy ? "处理中…" : "重新拉取" }}
          </button>
          <button v-if="updatable" class="btn primary" type="button" :disabled="busy" @click="emit('update')">
            {{ busy ? "更新中…" : "更新" }}
          </button>
          <button v-else-if="!installed" class="btn primary" type="button" :disabled="busy" @click="emit('install')">
            {{ busy ? "安装中…" : "安装到技能库" }}
          </button>
          <button v-if="installed" class="btn danger" type="button" :disabled="busy" @click="emit('uninstall')">
            卸载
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
</style>
