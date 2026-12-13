<script setup lang="ts">
/**
 * 全局确认框：替代浏览器原生 confirm，统一使用应用的弹层视觉。
 * 页面通过 confirmAction() 调用，结果以 Promise<boolean> 返回。
 */
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

import { useFocusTrap } from "@/composables/useFocusTrap";
import { confirmState, resolveConfirm } from "@/lib/confirm";
import AppIcon from "@/components/AppIcon.vue";

const panel = ref<HTMLElement | null>(null);
useFocusTrap(
  computed(() => !!confirmState.value),
  panel,
);

const cancel = () => resolveConfirm(false);
const confirm = () => resolveConfirm(true);

const onKey = (event: KeyboardEvent) => {
  if (event.key === "Escape" && confirmState.value) {
    event.preventDefault();
    cancel();
  }
};

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));
</script>

<template>
  <Teleport to="body">
    <div v-if="confirmState" class="overlay confirm-overlay" @click.self="cancel">
      <div
        ref="panel"
        class="modal confirm-modal"
        role="alertdialog"
        aria-modal="true"
        :aria-label="confirmState.title"
        tabindex="-1"
      >
        <div class="confirm-head">
          <div class="confirm-ico" :class="confirmState.tone">
            <AppIcon :name="confirmState.tone === 'danger' ? 'alert' : 'info'" :size="17" />
          </div>
          <div class="confirm-copy">
            <h3>{{ confirmState.title }}</h3>
            <p v-if="confirmState.tone === 'danger'">{{ $t("dialog.danger_note") }}</p>
          </div>
          <button class="icon-btn sm" type="button" :data-tip="$t('dialog.close')" :aria-label="$t('dialog.close')" @click="cancel">
            <AppIcon name="x" :size="14" />
          </button>
        </div>

        <div class="confirm-message">{{ confirmState.message }}</div>
        <div v-if="confirmState.details?.length" class="confirm-details">
          <div v-for="(line, i) in confirmState.details" :key="i" class="confirm-detail" :title="line">
            {{ line }}
          </div>
        </div>

        <div class="modal-foot confirm-foot">
          <button class="btn" type="button" @click="cancel">{{ confirmState.cancelText }}</button>
          <div class="grow"></div>
          <button class="btn confirm-accept" :class="confirmState.tone" type="button" @click="confirm">
            {{ confirmState.confirmText }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.confirm-overlay {
  padding-top: 16vh;
}

.confirm-modal {
  width: min(390px, calc(100vw - 32px));
  margin-top: 0;
  background:
    radial-gradient(360px 160px at 100% 0, color-mix(in oklab, var(--accent) 9%, transparent), transparent 72%),
    linear-gradient(155deg, color-mix(in oklab, var(--panel) 90%, #fff), var(--panel-2));
  box-shadow:
    0 32px 80px -18px rgba(16, 18, 22, .38),
    0 10px 24px -12px rgba(16, 18, 22, .22),
    inset 0 1px 0 rgba(255, 255, 255, .9);
}

.confirm-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  padding: 16px 16px 10px;
}

.confirm-ico {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  display: grid;
  place-items: center;
  flex: none;
  color: var(--accent);
  background: var(--accent-soft);
}

.confirm-ico.danger {
  color: var(--danger);
  background: var(--danger-soft);
}

.confirm-copy {
  flex: 1;
  min-width: 0;
}

.confirm-copy h3 {
  font-size: 13.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.confirm-copy p {
  margin-top: 2px;
  font-size: 10.5px;
  color: var(--danger);
}

.confirm-message {
  padding: 0 16px 4px 59px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--text-2);
  white-space: pre-line;
}

/* 明细：要删哪些对象、合计多少，避免只凭一句话就点确定。 */
.confirm-details {
  margin: 6px 16px 10px 59px;
  padding: 7px 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel-2);
  max-height: 128px;
  overflow: auto;
}

.confirm-detail {
  font-size: 11.5px;
  line-height: 1.65;
  color: var(--text-2);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.confirm-detail + .confirm-detail {
  border-top: 1px solid var(--border-soft);
  padding-top: 3px;
  margin-top: 3px;
}

.confirm-foot {
  margin-top: 14px;
}

.confirm-accept.danger {
  color: #fff;
  border-color: var(--danger);
  background: var(--danger);
}

.confirm-accept.danger:hover {
  background: color-mix(in oklab, var(--danger) 84%, #000);
}
</style>
