<script setup lang="ts">
import { ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";

export interface GroupDraft {
  id: string;
  name: string;
  desc: string;
  tags: string[];
  color: string;
  icon: string;
  skills: string[];
  agents: string[];
}

const props = defineProps<{
  group: GroupDraft | null;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "save", draft: GroupDraft): void;
}>();

const local = ref<GroupDraft | null>(null);
const tagsText = ref("");

watch(
  () => props.group,
  (value) => {
    local.value = value
      ? { ...value, tags: [...value.tags], skills: [...value.skills], agents: [...value.agents] }
      : null;
    tagsText.value = value ? value.tags.join(", ") : "";
  },
  { immediate: true },
);

const setTags = (event: Event) => {
  tagsText.value = (event.target as HTMLInputElement).value;
  if (!local.value) return;
  local.value.tags = tagsText.value
    .split(/[,，]/)
    .map((tag) => tag.trim())
    .filter(Boolean);
};

const icons = ["layers", "palette", "file", "note", "terminal", "sparkles", "flask", "folder", "search", "shield"];
</script>

<template>
  <div v-if="local" class="overlay" @click.self="emit('close')">
    <div class="modal" role="dialog" aria-modal="true">
      <div class="modal-head">
        <div>
          <h3>{{ local.id ? "编辑组合" : "新建组合" }}</h3>
          <p>先给组合一个清楚的定位，技能稍后从卡片里添加。</p>
        </div>
        <button class="icon-btn" type="button" data-tip="关闭" @click="emit('close')" aria-label="关闭">
          <AppIcon name="x" :size="16" />
        </button>
      </div>
      <div class="modal-body modal-body-tight">
        <div class="form-row">
          <label>名称</label>
          <input v-model="local.name" class="input" placeholder="例如：前端设计" />
        </div>
        <div class="form-row">
          <label>标签</label>
          <input
            :value="tagsText"
            class="input"
            placeholder="用逗号分隔，例如：设计, 前端"
            @input="setTags"
          />
        </div>
        <div class="form-row">
          <label>简介</label>
          <input v-model="local.desc" class="input" placeholder="这组技能解决什么问题" />
        </div>
        <div class="form-row">
          <label>图标</label>
          <div class="group-icon-row">
            <button
              v-for="icon in icons"
              :key="icon"
              class="group-icon-pick"
              :class="{ active: local.icon === icon }"
              type="button"
              :title="icon"
              :aria-label="`选择图标 ${icon}`"
              @click="local.icon = icon"
            >
              <AppIcon :name="icon" :size="15" />
            </button>
            <input v-model="local.color" class="input group-color" type="color" aria-label="组合颜色" />
          </div>
        </div>
      </div>
      <div class="modal-foot">
        <div class="grow"></div>
        <button class="btn" type="button" @click="emit('close')">取消</button>
        <button class="btn primary" type="button" @click="emit('save', local)">保存</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.group-icon-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
}
.group-icon-pick {
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--panel);
  color: var(--text-3);
}
.group-icon-pick:hover,
.group-icon-pick.active {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft, var(--panel-2));
}
.group-color {
  width: 34px;
  height: 28px;
  padding: 2px;
  margin-left: 4px;
}
</style>
