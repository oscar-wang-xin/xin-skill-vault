<script setup lang="ts">
/**
 * 设置 · 本地模型（提示词优化的 L2）。
 *
 * 这里只做三件事：探测（只连 127.0.0.1）、选模型、测一次连通性。
 * 选择与提示词优化页共用 lib/local-model.ts 的同一个值，改哪儿都同步。
 * 探测失败不是错误——规则体检本来就不依赖模型，所以只显示一行「未检测到」。
 */
import { onMounted, ref } from "vue";

import { useLocalModels } from "@/composables/useLocalModels";
import { t } from "@/i18n";
import { joinModelChoice, setModelChoice } from "@/lib/local-model";
import { serviceErrorText, testLocalModel } from "@/services/vault";

const { status, providers, available, activeModel, detect: probe } = useLocalModels();
const detecting = ref(false);
const testing = ref(false);
/** 上一次测试的结果：成功显示回复，失败显示 serviceErrorText。 */
const testResult = ref<{ ok: boolean; text: string } | null>(null);

async function detect(): Promise<void> {
  detecting.value = true;
  testResult.value = null;
  try {
    await probe();
  } finally {
    detecting.value = false;
  }
}

function onSelect(event: Event): void {
  setModelChoice((event.target as HTMLSelectElement).value);
  testResult.value = null;
}

async function test(): Promise<void> {
  testing.value = true;
  testResult.value = null;
  try {
    const { providerId, model } = activeModel.value;
    const reply = await testLocalModel(providerId, model);
    if (reply === null) {
      testResult.value = { ok: false, text: serviceErrorText(t("settings.local_model_test_failed")) };
      return;
    }
    testResult.value = { ok: true, text: t("settings.local_model_test_ok", { reply }) };
  } finally {
    testing.value = false;
  }
}

onMounted(() => {
  void detect();
});
</script>

<template>
  <h2>{{ $t("settings.local_model") }}</h2>
  <p>{{ $t("settings.local_model_desc") }}</p>

  <div class="set-group">
    <div class="set-row">
      <div class="sr-text">
        <b>{{ $t("settings.local_model_found") }}</b>
        <span v-if="status && !available">{{ $t("settings.local_model_none") }}</span>
        <span v-else-if="!status">{{ $t("settings.local_model_never_detected") }}</span>
        <span v-else>{{ providers.map((p) => p.name).join(" · ") }}</span>
      </div>
      <div class="sr-ctl">
        <button class="btn" type="button" :disabled="detecting" @click="detect">
          {{ detecting ? $t("settings.local_model_detecting") : $t("settings.local_model_detect") }}
        </button>
      </div>
    </div>

    <ul v-if="available" class="lm-list">
      <li v-for="provider in providers" :key="provider.id" class="lm-provider">
        <b>{{ provider.name }}</b>
        <code class="lm-base">{{ provider.baseUrl }}</code>
        <span class="lm-models">
          <code v-for="model in provider.models" :key="model">{{ model }}</code>
        </span>
      </li>
    </ul>

    <div class="set-row">
      <div class="sr-text">
        <b>{{ $t("settings.local_model_choice") }}</b>
        <span>{{ $t("settings.local_model_choice_tip") }}</span>
      </div>
      <div class="sr-ctl">
        <select
          class="input mode-select"
          :aria-label="$t('settings.local_model_choice')"
          :disabled="!available"
          :value="joinModelChoice(activeModel.providerId, activeModel.model)"
          @change="onSelect"
        >
          <template v-if="available">
            <optgroup v-for="provider in providers" :key="provider.id" :label="provider.name">
              <option v-for="model in provider.models" :key="model" :value="joinModelChoice(provider.id, model)">
                {{ model }}
              </option>
            </optgroup>
          </template>
          <option v-else value="">{{ $t("settings.local_model_none") }}</option>
        </select>
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text">
        <b>{{ $t("settings.local_model_test") }}</b>
        <span v-if="testResult" class="lm-result" :class="{ bad: !testResult.ok }">{{ testResult.text }}</span>
      </div>
      <div class="sr-ctl">
        <button class="btn" type="button" :disabled="testing || !available" @click="test">
          {{ testing ? $t("settings.local_model_testing") : $t("settings.local_model_test") }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* 只服务这一个区块的列表；类名前缀 lm- 避免和别的设置项撞名。 */
.lm-list {
  list-style: none;
  margin: 0 0 8px;
  padding: 0 4px 0 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.lm-provider {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
}

.lm-base {
  font-size: 11px;
  color: var(--text-3);
}

.lm-models {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 4px;
}

.lm-models code {
  padding: 1px 5px;
  border: 1px solid var(--border-soft);
  border-radius: 5px;
  font-size: 11px;
  color: var(--text-2);
}

.lm-result {
  color: var(--text-2);
}

.lm-result.bad {
  color: var(--danger);
}
</style>
