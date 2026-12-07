<script setup lang="ts">
/** 兜底路由：手误或旧深链不该白屏。 */
import { useRouter } from "vue-router";

import AppIcon from "@/components/AppIcon.vue";

const router = useRouter();
</script>

<template>
  <div class="view nf">
    <div class="empty">
      <div class="em-ico"><AppIcon name="compass" :size="20" /></div>
      <h4>{{ $t("ui.there_is_no_such_page") }}</h4>
      <p>{{ $t("ui.the_link_may_be_old_or_the_route_may_be_written_incorrectly_retu") }}</p>
      <div class="nf-actions">
        <button class="btn primary" type="button" :data-tip="$t('ui.return_to_skill_library_2')" @click="router.push('/library')">
          {{ $t("ui.return_to_skill_library") }}
        </button>
        <button class="btn" type="button" :data-tip="$t('ui.return_to_the_overview_to_view_the_current_status')" @click="router.push('/overview')">
          {{ $t("ui.go_to_overview") }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.nf {
  display: grid;
  place-items: center;
  min-height: 60vh;
}

.nf-actions {
  display: flex;
  justify-content: center;
  gap: 8px;
  margin-top: 14px;
}
</style>
