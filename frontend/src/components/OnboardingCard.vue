<script setup lang="ts">
import { computed, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useVault } from "@/stores/vault";

const KEY = "xsv2-onboarded";

const vault = useVault();
const dismissed = ref(readDismissed());

function readDismissed(): boolean {
  try {
    return localStorage.getItem(KEY) === "1";
  } catch {
    return false;
  }
}

// 只在「刚装好、库里还没有东西」时出现；已经有技能的机器不再打扰。
const visible = computed(
  () => !dismissed.value && vault.backendLoaded && vault.skills.length === 0,
);

function dismiss() {
  dismissed.value = true;
  try {
    localStorage.setItem(KEY, "1");
  } catch {
    /* 关掉只影响这一次会话。 */
  }
}
</script>

<template>
  <section v-if="visible" class="onboard-card">
    <div class="onb-head">
      <h3>{{ $t("onboarding.title") }}</h3>
      <button class="icon-btn sm" type="button" :data-tip="$t('onboarding.dismiss')"
          :aria-label="$t('onboarding.dismiss')" @click="dismiss">
        <AppIcon name="x" :size="12" />
      </button>
    </div>
    <ol class="onb-steps">
      <li>{{ $t("onboarding.step_library") }}</li>
      <li>{{ $t("onboarding.step_agents") }}</li>
      <li>{{ $t("onboarding.step_scan") }}</li>
    </ol>
    <div class="onb-actions">
      <RouterLink class="btn sm" to="/settings">{{ $t("onboarding.open_settings") }}</RouterLink>
      <RouterLink class="btn sm" to="/agent">{{ $t("onboarding.open_agents") }}</RouterLink>
      <RouterLink class="btn sm primary" to="/library">{{ $t("onboarding.open_library") }}</RouterLink>
    </div>
  </section>
</template>

<style scoped src="./OnboardingCard.css"></style>
