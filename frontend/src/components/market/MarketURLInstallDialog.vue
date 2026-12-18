<script setup lang="ts">
/**
 * 网址安装弹窗：输入、安装、结果都在同一个窗口里完成。
 *
 * 安装期间窗口不关闭（关闭按钮与 Esc 都被挡住），输入框变只读并显示
 * 「安装中…」；成功后给出「打开技能库查看」的入口，失败保留输入可重试。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { t } from "@/i18n";
import { isSecureRemoteURL } from "@/lib/url";
import { lastServiceError } from "@/services/vault";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";

const open = defineModel<boolean>("open", { default: false });
const emit = defineEmits<{ installed: [slug: string] }>();

const ui = useUiStore();
const vault = useVault();

const panel = ref<HTMLElement | null>(null);
const input = ref<HTMLInputElement | null>(null);
const url = ref("");
const busy = ref(false);
const done = ref<{ name: string; slug: string } | null>(null);
const error = ref("");

const canClose = computed(() => !busy.value);
useFocusTrap(computed(() => open.value), panel);

function reset() {
  url.value = "";
  busy.value = false;
  done.value = null;
  error.value = "";
}

function close() {
  if (!canClose.value) return;
  open.value = false;
}

async function submit() {
  if (busy.value || done.value) return;
  const raw = url.value.trim();
  if (!raw) {
    error.value = t("dialog.content_required");
    input.value?.focus();
    return;
  }
  if (!isSecureRemoteURL(raw)) {
    error.value = t("market.installation_failed_only_https_urls_are_supported");
    return;
  }
  error.value = "";
  busy.value = true;
  // 服务层把失败原因存进 lastServiceError；先记下安装前的快照，
  // 只有它变了才说明这条原因是这次安装产生的。
  const before = lastServiceError.value;
  const freshFailure = () => {
    const failure = lastServiceError.value;
    return failure && failure !== before ? failure : null;
  };
  try {
    const result = await vault.installMarket({
      url: raw,
      slug: "",
      name: "",
      version: "",
      sourceUrl: raw,
      update: false,
    });
    if (!result) {
      const failure = freshFailure();
      const detail =
        failure?.detail || failure?.message || t("market.unable_to_install_the_url");
      error.value = t("market.install_failed", { error: detail });
      return;
    }
    const name = result.name || result.slug;
    done.value = { name, slug: result.slug };
    const version = result.version ? ` v${result.version}` : "";
    ui.toast(t("market.installed_named", { name, version }), "ok");
    emit("installed", result.slug);
  } catch (err) {
    // 抛出来的错误也要落到界面上，否则弹窗看起来像没反应。
    const failure = freshFailure();
    const detail =
      failure?.detail ||
      failure?.message ||
      (err instanceof Error ? err.message : String(err));
    error.value = t("market.install_failed", { error: detail });
  } finally {
    busy.value = false;
  }
}

const onKey = (event: KeyboardEvent) => {
  if (!open.value) return;
  if (event.key === "Escape" && canClose.value) {
    event.preventDefault();
    close();
  }
};

watch(open, async (next) => {
  if (!next) return;
  reset();
  await nextTick();
  input.value?.focus();
});

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));
</script>

<template>
  <div v-if="open" class="overlay url-install-overlay" @click.self="close">
    <div ref="panel" class="modal url-install-modal" role="dialog" aria-modal="true" tabindex="-1">
      <div class="ui-head">
        <div class="ui-ico"><AppIcon name="link" :size="16" /></div>
        <div class="ui-copy">
          <h3>{{ $t("market.install_from_url") }}</h3>
          <p>{{ $t("market.supports_github_repository_skill_catalog_skill_md_or_zip_downloa") }}</p>
        </div>
        <button
          class="icon-btn sm"
          type="button"
          :disabled="busy"
          :data-tip="$t('dialog.close')"
          :aria-label="$t('dialog.close')"
          @click="close"
        >
          <AppIcon name="x" :size="12" />
        </button>
      </div>

      <div class="ui-body">
        <input
          ref="input"
          v-model="url"
          class="url-input"
          type="url"
          placeholder="https://github.com/owner/repo/tree/main/skills/name"
          spellcheck="false"
          :readonly="busy || !!done"
          @keydown.enter.prevent="submit"
        />

        <div v-if="busy" class="url-state" role="status">
          <span class="url-spinner" aria-hidden="true"></span>
          <span>{{ $t("market.installing") }}</span>
        </div>

        <div v-else-if="done" class="url-done" role="status">
          <AppIcon name="check" :size="14" />
          <span class="url-done-name">{{ done.name }}</span>
          <RouterLink
            class="btn sm primary"
            :to="{ path: '/library', query: { q: done.slug } }"
            @click="open = false"
          >
            {{ $t("market.open_vault_view") }}
          </RouterLink>
        </div>

        <p v-if="error" class="url-error" role="alert">{{ error }}</p>
      </div>

      <div class="ui-foot">
        <button class="btn sm" type="button" :disabled="busy" @click="close">
          {{ $t("dialog.cancel") }}
        </button>
        <button
          class="btn sm primary"
          type="button"
          :disabled="busy || !!done || !url.trim()"
          @click="submit"
        >
          {{ busy ? $t("market.installing") : $t("market.install") }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped src="./MarketURLInstallDialog.css"></style>
