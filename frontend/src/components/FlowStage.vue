<script setup lang="ts">
/**
 * 总览页的分发流程预览。
 *
 * 只做视觉演示：节点、技能名与统计全部来自真实技能库；
 * 动画表示「仓库 → 网关 → Agent」的路径，不代表此刻正在发生分发。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";

import { t, type MessageKey } from "@/i18n";
import { locale } from "@/lib/i18n";

import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import { useTablistKeys } from "@/composables/useTablistKeys";
import { APP_META } from "@/lib/app-meta";
import { VAULT_ROOT } from "@/lib/paths";
import type { Agent, Skill } from "@/lib/types";

const { onTablistKeydown } = useTablistKeys();

type Mode = "link" | "copy" | "smart";
type Target = {
  id: string;
  name: string;
  path: string;
  icon: string;
  short: string;
  color: string;
  on: boolean;
  hit: boolean;
  tagged: boolean;
  tag: string;
  note: string;
};

const props = defineProps<{
  skills: Skill[];
  agents: Agent[];
  linkMode?: string;
}>();

const modes: { id: Mode; nameKey: MessageKey; descKey: MessageKey; verbKey: MessageKey }[] = [
  { id: "link", nameKey: "flow.link_name", descKey: "flow.link_desc", verbKey: "flow.link_verb" },
  { id: "copy", nameKey: "flow.copy_name", descKey: "flow.copy_desc", verbKey: "flow.copy_verb" },
  { id: "smart", nameKey: "flow.auto_name", descKey: "flow.auto_desc", verbKey: "flow.auto_verb" },
];

const mode = ref<Mode>("link");
const modeInfo = computed(() => {
  const item = modes.find((entry) => entry.id === mode.value)!;
  return { name: t(item.nameKey), desc: t(item.descKey), verb: t(item.verbKey) };
});
const targets = reactive<Target[]>([]);

const caption = ref(t("flow.caption_idle"));
watch(locale, () => {
  caption.value = t("flow.caption_idle");
});
const capIn = ref(false);

const stageEl = ref<HTMLDivElement | null>(null);
const svgEl = ref<SVGSVGElement | null>(null);
const pktLayer = ref<SVGSVGElement | null>(null);
const srcEl = ref<HTMLDivElement | null>(null);
const hubEl = ref<HTMLDivElement | null>(null);
const listEl = ref<HTMLOListElement | null>(null);

let pkt: SVGCircleElement | null = null;
let srcPath: SVGPathElement | null = null;
let paths: SVGPathElement[] = [];
let alive = true;
let timers: number[] = [];
let ro: ResizeObserver | null = null;
const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
// 速度降低 1/3 => 时长变为原来的 1.5 倍。
const SRC_TRAVEL_MS = 780;
const TARGET_TRAVEL_MS = 960;

const NS = "http://www.w3.org/2000/svg";
const sleep = (ms: number) => new Promise<void>((resolve) => timers.push(window.setTimeout(resolve, ms)));

function el(name: string) {
  return document.createElementNS(NS, name);
}

function box(target: Element) {
  const stage = stageEl.value!.getBoundingClientRect();
  const rect = target.getBoundingClientRect();
  return {
    l: rect.left - stage.left,
    r: rect.right - stage.left,
    t: rect.top - stage.top,
    b: rect.bottom - stage.top,
    cx: (rect.left + rect.right) / 2 - stage.left,
    cy: (rect.top + rect.bottom) / 2 - stage.top,
  };
}

function layout() {
  const stage = stageEl.value;
  const svg = svgEl.value;
  if (!stage || !svg || !srcEl.value || !hubEl.value || !listEl.value) return;

  const rect = stage.getBoundingClientRect();
  svg.setAttribute("viewBox", `0 0 ${rect.width} ${rect.height}`);

  const source = box(srcEl.value);
  const hub = box(hubEl.value);

  if (srcPath) {
    srcPath.setAttribute(
      "d",
      hub.l > source.r
        ? `M${source.r - 1} ${source.cy} L${hub.l + 1} ${hub.cy}`
        : `M${source.cx} ${source.b + 1} L${hub.cx} ${hub.t - 1}`,
    );
  }

  const rows = Array.from(listEl.value.children) as HTMLElement[];
  rows.forEach((row, index) => {
    const path = paths[index];
    if (!path) return;
    const target = box(row);
    if (target.l > hub.r) {
      const mid = (hub.r + target.l) / 2;
      path.setAttribute(
        "d",
        `M${hub.r - 1} ${hub.cy} C${mid} ${hub.cy} ${mid} ${target.cy} ${target.l + 2} ${target.cy}`,
      );
    } else if (target.t > hub.b) {
      // 窄屏：Agent 列表换到下方，路径从网关底部沿左侧轨道展开。
      const x = target.l + 16;
      path.setAttribute(
        "d",
        `M${hub.cx} ${hub.b} C${hub.cx} ${hub.b + 24} ${x} ${hub.b + 2} ${x} ${hub.b + 26} L${x} ${target.cy - 8} Q${x} ${target.cy} ${target.l + 12} ${target.cy}`,
      );
    } else {
      const x = target.l - 12;
      path.setAttribute(
        "d",
        `M${hub.cx} ${hub.b} C${hub.cx} ${hub.b + 24} ${x} ${hub.b + 2} ${x} ${hub.b + 26} L${x} ${target.cy - 8} Q${x} ${target.cy} ${target.l - 12} ${target.cy}`,
      );
    }
  });
}

function buildWires() {
  const svg = svgEl.value;
  if (!svg) return;
  svg.innerHTML = "";
  srcPath = el("path") as SVGPathElement;
  srcPath.setAttribute("class", "live");
  svg.appendChild(srcPath);

  paths = targets.map(() => {
    const path = el("path") as SVGPathElement;
    path.setAttribute("class", "rest");
    svg.appendChild(path);
    return path;
  });

  const layer = pktLayer.value;
  if (!layer) return;
  layer.innerHTML = "";
  // 球面渐变：左上受光、右下收暗，配合 CSS 投影形成立体感。
  const defs = el("defs") as SVGDefsElement;
  const grad = el("radialGradient") as SVGRadialGradientElement;
  grad.setAttribute("id", "pkt-ball-grad");
  grad.setAttribute("cx", "34%");
  grad.setAttribute("cy", "28%");
  grad.setAttribute("r", "78%");
  const stops: { offset: string; color: string }[] = [
    { offset: "0%", color: "#727A86" },
    { offset: "28%", color: "#3B424C" },
    { offset: "72%", color: "#15191F" },
    { offset: "100%", color: "#07090C" },
  ];
  for (const stop of stops) {
    const item = el("stop") as SVGStopElement;
    item.setAttribute("offset", stop.offset);
    item.setAttribute("stop-color", stop.color);
    grad.appendChild(item);
  }
  defs.appendChild(grad);
  layer.appendChild(defs);
  pkt = el("circle") as SVGCircleElement;
  pkt.setAttribute("class", "pkt");
  pkt.setAttribute("r", "3.8");
  pkt.setAttribute("fill", "url(#pkt-ball-grad)");
  pkt.setAttribute("opacity", "0");
  layer.appendChild(pkt);
}

function travel(path: SVGPathElement | null, duration: number) {
  return new Promise<void>((resolve) => {
    if (!path || !pkt || reduced) {
      window.setTimeout(resolve, 120);
      return;
    }
    const length = path.getTotalLength();
    const start = performance.now();
    pkt.setAttribute("opacity", "1");
    const step = (now: number) => {
      if (!alive) return resolve();
      const progress = Math.min(1, (now - start) / duration);
      const eased = progress < 0.5 ? 2 * progress * progress : 1 - Math.pow(-2 * progress + 2, 2) / 2;
      const at = length * eased;
      const point = path.getPointAtLength(at);
      pkt!.setAttribute("cx", String(point.x));
      pkt!.setAttribute("cy", String(point.y));
      if (progress < 1) requestAnimationFrame(step);
      else {
        pkt!.setAttribute("opacity", "0");
        resolve();
      }
    };
    requestAnimationFrame(step);
  });
}

function tick(target: HTMLElement | null) {
  if (!target) return;
  target.classList.remove("tick");
  void target.offsetWidth;
  target.classList.add("tick");
}

function say(text: string) {
  caption.value = text;
  capIn.value = false;
  void caption.value;
  capIn.value = true;
}

let cursor = 0;
function nextSkill() {
  if (!props.skills.length) return null;
  const skill = props.skills[cursor % props.skills.length];
  cursor += 1;
  return skill;
}

async function loop() {
  while (alive) {
    if (!targets.length || !props.skills.length) {
      await sleep(900);
      continue;
    }
    const target = targets[cursor % targets.length];
    const skill = nextSkill();
    if (!skill) {
      await sleep(900);
      continue;
    }

    say(t("flow.caption_dispatch", { skill: skill.name, mode: modeInfo.value.verb, target: target.name }));
    tick(srcEl.value);
    await travel(srcPath, SRC_TRAVEL_MS);
    tick(hubEl.value);

    target.on = true;
    target.tagged = true;
    target.tag = `${skill.name} · ${modeInfo.value.verb}`;

    await sleep(150);
    const index = targets.indexOf(target);
    await travel(paths[index] ?? null, TARGET_TRAVEL_MS);

    target.on = false;
    target.tagged = false;
    target.hit = true;
    say(t("flow.caption_received", { target: target.name, skill: skill.name }));
    await sleep(120);
    target.hit = false;
    await sleep(1250);
  }
}

function setMode(id: Mode) {
  mode.value = id;
  say(t("flow.caption_mode", { desc: modeInfo.value.desc }));
}

function syncTargets() {
  const next = props.agents
    .filter((agent) => agent.detected)
    .slice(0, 5)
    .map((agent) => ({
      id: agent.id,
      name: agent.name,
      path: agent.path,
      icon: agent.icon || "",
      short: agent.short || agent.name.slice(0, 2),
      color: agent.color || "#94a3b8",
      on: false,
      hit: false,
      tagged: false,
      tag: "",
      note: props.linkMode === "symlink" ? t("flow.symlink") : t("flow.junction"),
    }));
  targets.splice(0, targets.length, ...next);
  nextTick(() => {
    buildWires();
    layout();
  });
}

watch(
  () => props.agents.map((agent) => `${agent.id}:${agent.detected}`).join("|"),
  syncTargets,
);
watch(
  () => props.linkMode,
  () => {
    for (const target of targets) target.note = props.linkMode === "symlink" ? t("flow.symlink") : t("flow.junction");
  },
);

onMounted(() => {
  syncTargets();
  ro = new ResizeObserver(() => layout());
  if (stageEl.value) ro.observe(stageEl.value);
  window.addEventListener("resize", layout);
  if (!reduced) void loop();
});

onBeforeUnmount(() => {
  alive = false;
  timers.forEach((timer) => window.clearTimeout(timer));
  timers = [];
  ro?.disconnect();
  window.removeEventListener("resize", layout);
});
</script>

<template>
  <section class="fv" :aria-label="$t('flow.aria')">
    <div class="fv-top">
      <div class="fv-tabs" role="tablist" :aria-label="$t('flow.tabs_aria')" @keydown="onTablistKeydown">
        <button
          v-for="item in modes"
          :key="item.id"
          type="button"
          role="tab"
          :aria-selected="mode === item.id"
          :tabindex="mode === item.id ? 0 : -1"
          :aria-label="$t(item.descKey)"
          :data-tip="$t(item.descKey)"
          @click="setMode(item.id)"
        >
          {{ $t(item.nameKey) }}
        </button>
      </div>
      <p class="fv-mode">{{ modeInfo.desc }}</p>
    </div>

    <div ref="stageEl" class="fv-stage">
      <svg ref="svgEl" class="fv-wires" aria-hidden="true"></svg>
      <svg ref="pktLayer" class="fv-packet" aria-hidden="true"></svg>

      <div ref="srcEl" class="fv-node fv-src">
        <span class="fv-glyph"><AppIcon name="database" :size="17" /></span>
        <b>{{ $t("flow.local_vault") }}</b>
        <small>{{ VAULT_ROOT }}</small>
      </div>

      <div ref="hubEl" class="fv-node fv-hub">
        <span class="fv-glyph"><AppIcon name="package" :size="17" /></span>
        <b>Xin Skill Vault</b>
        <small>v{{ APP_META.version }}</small>
        <i>{{ modeInfo.name }}</i>
      </div>

      <ol ref="listEl" class="fv-targets">
        <li
          v-for="target in targets"
          :key="target.id"
          :class="{ on: target.on, hit: target.hit, tagged: target.tagged }"
        >
          <i class="dot"></i>
          <AgentGlyph :icon="target.icon" :short="target.short" :color="target.color" :size="18" />
          <b>{{ target.name }} <span>{{ target.path }}</span></b>
          <em>{{ target.note }}</em>
          <span class="tag">{{ target.tag }}</span>
        </li>
      </ol>

      <p v-if="!targets.length" class="fv-empty">
        {{ $t("flow.empty_hint") }}
      </p>
    </div>

    <div class="fv-foot">
      <p class="fv-cap" :class="{ in: capIn }" aria-live="polite">{{ caption }}</p>
    </div>
  </section>
</template>
