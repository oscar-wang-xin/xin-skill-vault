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
      <h4>没有这个页面</h4>
      <p>链接可能是旧的，或者路由写错了。回技能库继续。</p>
      <div class="nf-actions">
        <button class="btn primary" type="button" data-tip="返回技能库" @click="router.push('/library')">
          回技能库
        </button>
        <button class="btn" type="button" data-tip="回到总览查看当前状态" @click="router.push('/overview')">
          去总览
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
