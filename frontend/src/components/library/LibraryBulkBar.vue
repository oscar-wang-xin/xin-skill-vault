<script setup lang="ts">
import AppIcon from "@/components/AppIcon.vue";

defineProps<{ count: number; distributableCount?: number }>();
const emit = defineEmits<{
  (e: "distribute"): void;
  (e: "enable"): void;
  (e: "disable"): void;
  (e: "delete"): void;
  (e: "export"): void;
  (e: "tag"): void;
  (e: "clear"): void;
}>();
</script>

<template>
  <div class="bulkbar">
    <span>{{ $t("library.selected_skills", { count }) }}</span>
    <button
      class="btn sm"
      type="button"
      :disabled="distributableCount === 0"
      :title="distributableCount === 0 ? $t('library.all_selected_disabled') : $t('library.distribute_selected')"
      @click="emit('distribute')"
    >
      <AppIcon name="distribute" :size="13" /> {{ $t("library.distribute") }}
    </button>
    <button class="btn sm" type="button" :title="$t('library.enable_selected_skills')" @click="emit('enable')">
      <AppIcon name="checkCircle" :size="13" /> {{ $t("library.enable") }}
    </button>
    <button class="btn sm" type="button" :title="$t('library.disable_the_selected_skills_and_move_them_to_disabled')" @click="emit('disable')">
      <AppIcon name="x" :size="13" /> {{ $t("library.deactivate") }}
    </button>
    <button class="btn sm danger-hover" type="button" :title="$t('library.delete_selected_skills')" @click="emit('delete')">
      <AppIcon name="trash" :size="13" /> {{ $t("library.delete") }}
    </button>
    <button class="btn sm" type="button" :title="$t('library.package_the_selected_skills_into_zip_2')" @click="emit('export')">
      <AppIcon name="package" :size="13" /> {{ $t("library.packaging") }}
    </button>
    <button class="btn sm" type="button" :title="$t('library.edit_tags_in_batches')" @click="emit('tag')">
      <AppIcon name="tag" :size="13" /> {{ $t("library.tag_2") }}
    </button>
    <div class="grow"></div>
    <button class="btn sm ghost" type="button" @click="emit('clear')">{{ $t("library.deselect") }}</button>
  </div>
</template>

<style scoped>
.grow { flex: 1; }
</style>
