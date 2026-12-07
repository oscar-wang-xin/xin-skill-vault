<script setup lang="ts">
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import type { Skill } from "@/lib/types";
import type { ProjectSkillDiffDTO } from "@/services/vault";

type SyncAgent = { id: string; name: string; icon?: string; short?: string; color?: string };

defineProps<{
  open: boolean;
  skill: Skill | null;
  agents: SyncAgent[];
  agentId: string;
  diff: ProjectSkillDiffDTO | null;
  busy: boolean;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "change-agent", agentId: string): void;
  (e: "pull"): void;
  (e: "push"): void;
}>();

const statusLabel: Record<string, string> = {
  same: "两边一致",
  "project-newer": "项目里的版本较新",
  "library-newer": "技能库里的版本较新",
  link: "项目里用的是链接",
  missing: "项目里没有这个技能",
  invalid: "读不了项目里的版本",
};
const statusClass: Record<string, string> = {
  same: "success",
  "project-newer": "warn",
  "library-newer": "info",
  link: "outline",
  missing: "danger",
  invalid: "danger",
};
</script>

<template>
  <div v-if="open && skill" class="overlay" @click.self="emit('close')">
    <div class="modal" role="dialog" aria-modal="true">
      <div class="modal-head">
        <div>
          <h3>项目与技能库对比</h3>
          <p>{{ skill.name }}</p>
        </div>
        <button class="icon-btn" type="button" data-tip="关闭" @click="emit('close')" aria-label="关闭">
          <AppIcon name="x" :size="16" />
        </button>
      </div>
      <div class="modal-body modal-body-tight">
        <div class="form-row">
          <label>Agent 目录</label>
          <div class="sync-agent-row">
            <AgentGlyph
              :icon="agents.find((agent) => agent.id === agentId)?.icon"
              :short="agents.find((agent) => agent.id === agentId)?.short"
              :color="agents.find((agent) => agent.id === agentId)?.color"
              :size="18"
            />
            <select class="input" :value="agentId" @change="emit('change-agent', ($event.target as HTMLSelectElement).value)">
              <option v-for="agent in agents" :key="agent.id" :value="agent.id">{{ agent.name }}</option>
            </select>
          </div>
        </div>
        <div v-if="busy" class="muted sync-loading">正在读取两边的文件…</div>
        <template v-else-if="diff">
          <div class="sync-status">
            <span class="badge" :class="statusClass[diff.status]">{{ statusLabel[diff.status] || diff.status }}</span>
            <span v-if="diff.status === 'link'" class="muted">链接和技能库共用同一份文件，更新技能库就会同步。</span>
          </div>
          <div class="sync-columns">
            <div class="sync-col">
              <div class="sync-col-head">技能库</div>
              <div class="sync-hash">{{ diff.libraryHash || "—" }}</div>
              <div class="muted">{{ diff.libraryVersion || "—" }} · {{ diff.libraryModTime || "—" }}</div>
            </div>
            <div class="sync-arrow">→</div>
            <div class="sync-col">
              <div class="sync-col-head">项目里的版本</div>
              <div class="sync-hash">{{ diff.projectHash || "—" }}</div>
              <div class="muted">{{ diff.projectVersion || "—" }} · {{ diff.projectModTime || "—" }}</div>
            </div>
          </div>
          <div class="sync-path">{{ diff.targetPath }}</div>
        </template>
        <div v-else class="muted sync-loading">读不了项目里的版本信息。</div>
      </div>
      <div class="modal-foot">
        <button class="btn" type="button" @click="emit('close')">关闭</button>
        <div class="grow"></div>
        <button
          v-if="diff && diff.status !== 'same' && diff.status !== 'link'"
          class="btn"
          type="button"
          :disabled="busy"
          @click="emit('push')"
        ><AppIcon name="distribute" :size="13" /> 用技能库覆盖项目</button>
        <button
          v-if="diff && (diff.status === 'project-newer' || diff.status === 'invalid')"
          class="btn primary"
          type="button"
          :disabled="busy"
          @click="emit('pull')"
        ><AppIcon name="download" :size="13" /> 用项目更新库</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.sync-agent-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.sync-agent-row select {
  flex: 1;
  min-width: 0;
}
.sync-loading { padding: 16px 0; font-size: 12px; }
.sync-status { display: flex; align-items: center; gap: 8px; margin: 12px 0; font-size: 11.5px; }
.sync-columns { display: grid; grid-template-columns: 1fr 18px 1fr; align-items: center; gap: 8px; }
.sync-col { border: 1px solid var(--border); border-radius: var(--radius); padding: 10px; min-width: 0; }
.sync-col-head { font-size: 11px; color: var(--text-3); margin-bottom: 6px; }
.sync-hash { font-family: var(--mono); font-size: 10.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sync-arrow { text-align: center; color: var(--text-4); }
.sync-path { margin-top: 10px; font-family: var(--mono); font-size: 10px; color: var(--text-4); word-break: break-all; }
</style>
