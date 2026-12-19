<script setup lang="ts">
/**
 * 提示词优化（Prompt Lab）。
 *
 * 左边编辑、右边体检、底部三个视图（原始 / 优化后 / 对比）。
 * 规则全部在 Go 的 internal/promptlab 里实现，这里只渲染 + 把采纳结果写回文本框，
 * 所以页面里没有任何一条「前端版规则」。
 *
 * 两条边界写死在交互里：
 * - 不偷偷写回：改写只落在左边的文本框，保存必须点「保存」；
 * - 不自己改原话：只有后端给了 Fix 的条目才有「采纳」按钮，
 *   「全部采纳」只收 Auto 的那部分（安全清理 + 参数化），需要逐条确认的改动留在列表里等人点。
 *
 * L2（本地小模型）只做一件事：对「有定位区间」的 finding 改它所在的那一句。
 * 改完由后端过闸门，这里只管把返回的 text / review 写回文本框，或按 reason 弹一句提示。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";

import AppIcon from "@/components/AppIcon.vue";
import AppSelect from "@/components/AppSelect.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { useLocalModels } from "@/composables/useLocalModels";
import { t, type MessageKey } from "@/i18n";
import { copyText } from "@/lib/clipboard";
import { locale } from "@/lib/i18n";
import { joinModelChoice, setModelChoice } from "@/lib/local-model";
import { byteToCharIndex, promptDiff, promptDiffSummary, usableSpan } from "@/lib/promptlab";
import {
  clearPromptLabDraft,
  loadPromptLabDraft,
  savePromptLabDraft,
} from "@/lib/promptlab-draft";
import { takePromptLabHandoff } from "@/lib/promptlab-handoff";
import { promptLabSamples } from "@/lib/promptlab-samples";
import { useUiStore } from "@/stores/ui";
import {
  applyAllPromptFixes,
  applyPromptFix,
  applyPromptTemplate,
  createPrompt,
  listPromptCategories,
  listPrompts,
  polishPromptFinding,
  reviewPrompt,
  serviceErrorText,
  suggestPromptTips,
  updatePrompt,
  type PromptCategoryDTO,
  type PromptDTO,
  type PromptLabPolishDTO,
  type PromptLabReviewDTO,
  type PromptLabSuggestionDTO,
} from "@/services/vault";

type LabFinding = NonNullable<PromptLabReviewDTO["findings"]>[number];
type ViewMode = "origin" | "result" | "diff";
type MenuKind = "none" | "library" | "sample";

const UNCATEGORIZED = "未分类";
const DEBOUNCE_MS = 250;

const route = useRoute();
const ui = useUiStore();

const text = ref("");
/** 上一次「原始」文本：手动输入会刷新它，采纳改写不会——对比看的就是改写痕迹。 */
const origin = ref("");
const review = ref<PromptLabReviewDTO | null>(null);
/** 「可借鉴」：体检之后顺带从技巧缓存 + 我的提示词库里捞回来的 2–3 条（L1）。 */
const suggestions = ref<PromptLabSuggestionDTO[]>([]);
/** 当前展开全文的那条（按推荐 id；同一时间只展开一条）。 */
const expandedSuggestion = ref("");
/** 「可借鉴」默认折叠成一行，点开才看列表——把高度让给问题列表。 */
const suggestOpen = ref(false);
const mode = ref<ViewMode>("origin");
const menu = ref<MenuKind>("none");
/** 保存弹窗（存为提示词 / 保存新版本）的开合。 */
const saveOpen = ref(false);
const savePanel = ref<HTMLElement | null>(null);
useFocusTrap(saveOpen, savePanel);
const undoStack = ref<string[]>([]);
const textarea = ref<HTMLTextAreaElement | null>(null);

const loaded = ref<{ id: string; title: string; category: string; tags: string[] } | null>(null);
/** 载入时那个版本的正文：用来判断「另存为新版本」会不会生成同内容版本。 */
const loadedBody = ref("");
const library = ref<PromptDTO[]>([]);
const categories = ref<PromptCategoryDTO[]>([]);
const libraryLoaded = ref(false);

const saveForm = ref({ title: "", category: "", tags: "", note: "" });
const saving = ref(false);
const serviceWarned = ref(false);

/** 本地模型探测（顶栏选择与设置页共用一份逻辑）。 */
const {
  providers: localProviders,
  available: localAvailable,
  activeModel,
  detect: detectLocalModels,
} = useLocalModels();
/** 正在改写的那条 finding（`rule#occurrence`）；空串表示没有在跑。 */
const polishing = ref("");
/** 正在采纳（单条 / 全部）：挡住快速双击导致的重复应用与重复压撤销栈。 */
const adopting = ref(false);
/** 当前 review 是对哪一版文本做的；与 text 不一致时不能拿旧 occurrence 去应用。 */
const reviewedText = ref("");

/* ---------- 派生状态 ---------- */

const findings = computed<LabFinding[]>(() => review.value?.findings ?? []);
const dims = computed(() => review.value?.dims ?? []);
const vars = computed(() => review.value?.vars ?? []);
const stats = computed(() => review.value?.stats ?? null);
const isEmpty = computed(() => text.value.trim() === "");
const hasReview = computed(() => review.value !== null && !isEmpty.value);
const autoFixable = computed(() => findings.value.filter((f) => f.fix?.auto).length);
const potentialGain = computed(() => Math.max(0, (review.value?.potential ?? 0) - (review.value?.score ?? 0)));
const canSaveAsVersion = computed(() => Boolean(loaded.value?.id));
/** 正文与原版本相同、也没填版本说明：另存只会得到一份同内容版本。 */
const saveUnchanged = computed(
  () => canSaveAsVersion.value && text.value === loadedBody.value && saveForm.value.note.trim() === "",
);

const diffRows = computed(() => (mode.value === "diff" ? promptDiff(origin.value, text.value) : []));
const diffSummary = computed(() => promptDiffSummary(diffRows.value));

const categoryNames = computed(() => {
  const names = categories.value.map((c) => c.name);
  if (!names.includes(UNCATEGORIZED)) names.unshift(UNCATEGORIZED);
  return names;
});

const samples = computed(() => promptLabSamples(locale.value));

/** 内置分类「未分类」在界面上要翻译，用户自建的分类原样显示。 */
const categoryLabel = (name: string): string =>
  name === UNCATEGORIZED ? t("prompts.uncategorized") : name;

/** 保存弹窗里 AppSelect 的选项。 */
const categoryOptions = computed(() =>
  categoryNames.value.map((name) => ({ value: name, label: categoryLabel(name) })),
);

/** 后端不可用且一直没有结果时，右栏说明原因，而不是一直转圈。 */
const unavailable = computed(() => serviceWarned.value && review.value === null && !isEmpty.value);

/* ---------- 体检（250ms 防抖 + 序号丢弃过期响应） ---------- */

let timer: ReturnType<typeof setTimeout> | undefined;
// silent 用在「这次改文本是脚本干的」的时候：不触发防抖体检，由调用方自己安排。
let silent = false;
let seq = 0;

/**
 * 换文本但不触发防抖体检：由调用方自己安排后续（应用改写时直接用返回的 review）。
 * 值没变时不动 silent —— 否则下一次真实输入会被静默吞掉。
 */
function setTextSilently(next: string): void {
  if (next === text.value) return;
  silent = true;
  text.value = next;
}

function scheduleReview(): void {
  if (timer) clearTimeout(timer);
  timer = setTimeout(() => {
    timer = undefined;
    void runReview();
  }, DEBOUNCE_MS);
}

async function runReview(): Promise<void> {
  // 手动触发（撤销、采纳前同步体检）时取消还没到点的防抖，避免重复请求。
  if (timer) {
    clearTimeout(timer);
    timer = undefined;
  }
  if (isEmpty.value) {
    seq += 1;
    review.value = null;
    reviewedText.value = "";
    clearSuggestions();
    return;
  }
  const mine = ++seq;
  const value = text.value;
  const result = await reviewPrompt(value);
  if (mine !== seq) return; // 过期响应直接丢掉
  if (!result) {
    warnService();
    return;
  }
  review.value = result;
  reviewedText.value = value;
  // 体检成功之后顺带取一次「可借鉴」：拿不到就静默清空，不影响体检结果。
  void runSuggest(value);
}

/* ---------- 可借鉴（L1 语料检索） ---------- */

let suggestSeq = 0;

function clearSuggestions(): void {
  suggestSeq += 1; // 在途的推荐响应作废
  suggestions.value = [];
  expandedSuggestion.value = "";
}

/**
 * 按当前文本取一次「可借鉴」。
 *
 * 独立序号丢弃过期响应（体检与推荐是两次调用，回来的顺序不保证）；
 * 后端不可用 / 没有命中时静默清空，不弹 toast —— 这块是「有就显示」的加分项。
 * 正在体检的那条提示词自己不算「可借鉴」，所以要把 id 传下去。
 */
async function runSuggest(value: string): Promise<void> {
  const mine = ++suggestSeq;
  const list = await suggestPromptTips(value, loaded.value?.id ?? "");
  if (mine !== suggestSeq) return;
  suggestions.value = list ?? [];
  // 展开着的那条如果被换掉了，就收起，避免 <pre> 里显示上一条的正文。
  if (!suggestions.value.some((s) => s.id === expandedSuggestion.value)) expandedSuggestion.value = "";
}

/** 来源徽章：技巧清单里的 / 自己提示词库里的。 */
const sourceLabel = (source: string): string =>
  t(source === "library" ? "promptlab.suggest_library" : "promptlab.suggest_tip");

/** 主题标签：命中主题的 key 由后端给（task / output / …），文案按 key 取。 */
const topicLabel = (topic: string): string => (topic ? t(`promptlab.topic.${topic}` as MessageKey) : "");

function toggleSuggestion(id: string): void {
  expandedSuggestion.value = expandedSuggestion.value === id ? "" : id;
}

async function copySuggestion(suggestion: PromptLabSuggestionDTO): Promise<void> {
  const ok = await copyText(suggestion.body);
  ui.toast(t(ok ? "promptlab.suggest_copied" : "promptlab.copy_failed"), ok ? "ok" : "warn");
}

watch(text, () => {
  if (silent) {
    silent = false;
    return;
  }
  scheduleReview();
});

function warnService(): void {
  if (serviceWarned.value) return;
  serviceWarned.value = true;
  ui.toast(t("promptlab.service_unavailable"), "warn");
}

/* ---------- 改写 ---------- */

function pushUndo(previous: string): void {
  undoStack.value.push(previous);
  if (undoStack.value.length > 40) undoStack.value.shift();
}

/** 应用后端返回的新文本 + 新体检（不再多调一次 review）。 */
function applyRewrite(nextText: string, nextReview: PromptLabReviewDTO): void {
  setTextSilently(nextText);
  review.value = nextReview;
  reviewedText.value = nextText;
  seq += 1; // 在途的体检响应作废
  // 采纳之后 findings 变了，「可借鉴」也得跟着换一批——否则会推荐已经修好的那条。
  void runSuggest(nextText);
}

/** findings 是否仍对应当前正文：防抖窗口内改过文本就不能拿旧 occurrence 去应用。 */
const reviewIsCurrent = (): boolean => review.value !== null && text.value === reviewedText.value;

/** 旧 occurrence 不能拿去改新文本：先同步重新体检，再让用户重试。 */
function warnStaleReview(): void {
  void runReview();
  ui.toast(t("promptlab.review_stale"), "warn");
}

async function adopt(finding: LabFinding): Promise<void> {
  if (!finding.fix || adopting.value) return;
  if (!reviewIsCurrent()) {
    warnStaleReview();
    return;
  }
  const snapshot = text.value;
  adopting.value = true;
  try {
    const result = await applyPromptFix(snapshot, finding.rule, finding.occurrence);
    if (!result) {
      warnService();
      return;
    }
    if (!result.changed) {
      ui.toast(t("promptlab.applied_none"), "warn");
      return;
    }
    // 请求期间用户又改了文本：结果基于旧文本，不能覆盖新输入。
    if (text.value !== snapshot || reviewedText.value !== snapshot) {
      warnStaleReview();
      return;
    }
    pushUndo(snapshot);
    applyRewrite(result.text, result.review);
    ui.toast(t("promptlab.applied_one"));
  } finally {
    adopting.value = false;
  }
}

async function adoptAll(): Promise<void> {
  if (isEmpty.value || adopting.value) return;
  if (!reviewIsCurrent()) {
    warnStaleReview();
    return;
  }
  const snapshot = text.value;
  adopting.value = true;
  try {
    const result = await applyAllPromptFixes(snapshot);
    if (!result) {
      warnService();
      return;
    }
    if (!result.changed) {
      ui.toast(t("promptlab.applied_none"), "warn");
      return;
    }
    if (text.value !== snapshot || reviewedText.value !== snapshot) {
      warnStaleReview();
      return;
    }
    pushUndo(snapshot);
    applyRewrite(result.text, result.review);
    ui.toast(t("promptlab.applied_many", { count: result.applied?.length ?? 0 }));
  } finally {
    adopting.value = false;
  }
}

/**
 * 按模板重排（opt-in）：只搬原句、补标题和缺失小节，不改写内容。
 * 改完直接切到「对比」，让人一眼看见句子被搬去哪儿了——这个动作动的是整篇结构。
 */
async function reflowTemplate(): Promise<void> {
  if (isEmpty.value) {
    ui.toast(t("promptlab.template_noop"), "warn");
    return;
  }
  const result = await applyPromptTemplate(text.value);
  if (!result) {
    warnService();
    return;
  }
  if (!result.changed) {
    ui.toast(t("promptlab.template_noop"));
    return;
  }
  pushUndo(text.value);
  applyRewrite(result.text, result.review);
  mode.value = "diff";
  ui.toast(t("promptlab.template_applied"));
}

function undo(): void {
  const previous = undoStack.value.pop();
  if (previous === undefined) {
    ui.toast(t("promptlab.undo_empty"), "warn");
    return;
  }
  setTextSilently(previous);
  void runReview();
  ui.toast(t("promptlab.undone"));
}

/* ---------- 本地模型（L2） ---------- */

/** 闸门的结论 → 文案 key；后端给了别的 reason 时走兜底文案。 */
const POLISH_REASON_KEYS: Record<string, MessageKey> = {
  no_gain: "promptlab.polish_reason_no_gain",
  new_error: "promptlab.polish_reason_new_error",
  vars_lost: "promptlab.polish_reason_vars_lost",
  empty_reply: "promptlab.polish_reason_empty_reply",
  too_long: "promptlab.polish_reason_too_long",
};

/** 顶栏下拉改选择：写回 localStorage，设置页也用同一个值。 */
function onModelSelect(event: Event): void {
  setModelChoice((event.target as HTMLSelectElement).value);
}

/** 一条 finding 的稳定 key（同一时间只跑一次改写，按钮只禁用正在改的那条）。 */
const findingKey = (finding: LabFinding): string => `${finding.rule}#${finding.occurrence}`;

/** 只有「有定位区间」的 finding 才让模型改：没 span 的没法按句子改。 */
const canModelRewrite = (finding: LabFinding): boolean =>
  localAvailable.value && finding.spanStart >= 0 && finding.spanEnd > finding.spanStart;

/** 未采纳时按 reason 弹一句；文本没有被改动。 */
function warnPolished(result: PromptLabPolishDTO): void {
  const key = POLISH_REASON_KEYS[result.reason ?? ""] ?? "promptlab.polish_rejected";
  ui.toast(t(key, { before: result.before, after: result.after }), "warn");
}

/** 让本地模型按这条诊断改这一句：过了闸门才写回文本框，没过只提示。 */
async function rewriteWithModel(finding: LabFinding): Promise<void> {
  if (polishing.value) return;
  if (!reviewIsCurrent()) {
    warnStaleReview();
    return;
  }
  const snapshot = text.value;
  const { providerId, model } = activeModel.value;
  polishing.value = findingKey(finding);
  try {
    const result = await polishPromptFinding(snapshot, finding.rule, finding.occurrence, providerId, model);
    if (!result) {
      ui.toast(serviceErrorText(t("promptlab.polish_failed")), "danger");
      return;
    }
    if (!result.accepted) {
      warnPolished(result);
      return;
    }
    // 请求期间文本变了：旧 occurrence 的结果不能写回。
    if (text.value !== snapshot || reviewedText.value !== snapshot) {
      warnStaleReview();
      return;
    }
    pushUndo(snapshot);
    applyRewrite(result.text, result.review);
    ui.toast(t("promptlab.polish_applied", { before: result.before, after: result.after }));
  } finally {
    polishing.value = "";
  }
}

/* ---------- 交互 ---------- */

function onInput(event: Event): void {
  const value = (event.target as HTMLTextAreaElement).value;
  text.value = value;
  // 手动改过就以当前内容为新的「原始」基线，对比不会混进人手写的部分。
  origin.value = value;
}

async function focusFinding(finding: LabFinding): Promise<void> {
  if (finding.spanStart < 0 || finding.spanEnd <= finding.spanStart) return;
  // 高亮要落在 textarea 上，先切回「原始」视图。
  mode.value = "origin";
  await nextTick();
  const el = textarea.value;
  if (!el) return;
  if (!usableSpan(finding.spanStart, finding.spanEnd, text.value)) return;
  el.focus();
  el.setSelectionRange(
    byteToCharIndex(text.value, finding.spanStart),
    byteToCharIndex(text.value, finding.spanEnd),
  );
}

async function copyCurrent(): Promise<void> {
  const ok = await copyText(text.value);
  ui.toast(t(ok ? "promptlab.copied" : "promptlab.copy_failed"), ok ? "ok" : "warn");
}

function clearAll(): void {
  setTextSilently("");
  origin.value = "";
  review.value = null;
  reviewedText.value = "";
  clearSuggestions();
  loaded.value = null;
  loadedBody.value = "";
  undoStack.value = [];
  mode.value = "origin";
  menu.value = "none";
  seq += 1;
  // 「清空」是草稿唯一的删除入口：清了之后离开再回来就是干净页面。
  clearPromptLabDraft();
}

function toggleMenu(kind: MenuKind): void {
  menu.value = menu.value === kind ? "none" : kind;
  if (menu.value === "library" && !libraryLoaded.value) void loadLibrary();
}

/** 存为提示词 / 保存新版本：打开弹窗表单。 */
function openSaveDialog(): void {
  saveOpen.value = true;
  void loadCategories();
}

function closeSaveDialog(): void {
  saveOpen.value = false;
}

/** Esc 关闭保存弹窗（焦点陷阱保证焦点在弹窗内，window 监听最稳）。 */
function onDocKeyDown(event: KeyboardEvent): void {
  if (event.key === "Escape" && saveOpen.value) {
    event.preventDefault();
    closeSaveDialog();
  }
}

function useSample(id: string): void {
  const sample = samples.value.find((s) => s.id === id);
  if (!sample) return;
  setTextSilently(sample.body);
  origin.value = sample.body;
  loaded.value = null;
  loadedBody.value = "";
  undoStack.value = [];
  mode.value = "origin";
  menu.value = "none";
  void runReview();
  ui.toast(t("promptlab.loaded_sample"));
}

function usePrompt(prompt: PromptDTO): void {
  setTextSilently(prompt.body);
  origin.value = prompt.body;
  loaded.value = {
    id: prompt.id,
    title: prompt.title,
    category: prompt.category,
    tags: [...(prompt.tags ?? [])],
  };
  loadedBody.value = prompt.body;
  saveForm.value = {
    title: prompt.title,
    category: prompt.category,
    tags: (prompt.tags ?? []).join(", "),
    note: "",
  };
  undoStack.value = [];
  mode.value = "origin";
  menu.value = "none";
  void runReview();
  ui.toast(t("promptlab.loaded_from_library", { title: prompt.title }));
}

/* ---------- 提示词库 ---------- */

async function loadLibrary(): Promise<void> {
  const list = await listPrompts();
  libraryLoaded.value = true;
  library.value = list ?? [];
}

async function loadCategories(): Promise<void> {
  const list = await listPromptCategories();
  categories.value = list ?? [];
}

/* ---------- 保存 ---------- */

function splitTags(raw: string): string[] {
  return raw
    .split(/[,，、]/)
    .map((tag) => tag.trim())
    .filter(Boolean);
}

async function doSave(): Promise<void> {
  if (isEmpty.value) {
    ui.toast(t("promptlab.save_needs_body"), "warn");
    return;
  }
  const previous = loaded.value;
  saving.value = true;
  try {
    if (previous?.id) {
      // 正文与原版本相同又没有版本说明：不生成同内容版本。
      if (saveUnchanged.value) {
        ui.toast(t("promptlab.save_unchanged"), "warn");
        return;
      }
      // 从库里载入的：走版本体系，原版本不动。
      const body = text.value;
      const saved = await updatePrompt({
        id: previous.id,
        title: previous.title,
        category: previous.category,
        body,
        tags: previous.tags,
        note: saveForm.value.note.trim(),
        newVersion: true,
      });
      if (!saved) {
        ui.toast(t("promptlab.save_failed", { reason: serviceErrorText(t("promptlab.save_failed_unknown")) }), "danger");
        return;
      }
      loaded.value = {
        id: saved.id,
        title: saved.title,
        category: saved.category,
        tags: [...(saved.tags ?? [])],
      };
      loadedBody.value = body;
      saveOpen.value = false;
      ui.toast(t("promptlab.saved_new_version", { title: saved.title }));
      return;
    }

    const title = saveForm.value.title.trim();
    if (!title) {
      ui.toast(t("promptlab.save_needs_title"), "warn");
      return;
    }
    const body = text.value;
    const created = await createPrompt({
      title,
      category: saveForm.value.category || UNCATEGORIZED,
      body,
      tags: splitTags(saveForm.value.tags),
    });
    if (!created) {
      ui.toast(t("promptlab.save_failed", { reason: serviceErrorText(t("promptlab.save_failed_unknown")) }), "danger");
      return;
    }
    loaded.value = {
      id: created.id,
      title: created.title,
      category: created.category,
      tags: [...(created.tags ?? [])],
    };
    loadedBody.value = body;
    saveOpen.value = false;
    void loadLibrary();
    ui.toast(t("promptlab.saved_prompt", { title: created.title }));
  } finally {
    saving.value = false;
  }
}

/* ---------- i18n 动态 key ---------- */

const ruleKey = (rule: string, field: "title" | "why"): MessageKey =>
  `promptlab.rule.${rule}.${field}` as MessageKey;
const dimKey = (key: string): MessageKey => `promptlab.dim.${key}` as MessageKey;
const sampleKey = (id: string): MessageKey => `promptlab.sample_${id}` as MessageKey;

function barWidth(got: number, max: number): string {
  if (max <= 0) return "0%";
  return `${Math.max(0, Math.min(100, Math.round((got / max) * 100)))}%`;
}

/* ---------- 挂载：优先交接内容，其次 ?prompt=<id> ---------- */

/** 点击菜单以外的任何地方收起下拉（三个下拉都包在 .pl-menu-wrap 里）。 */
function onDocPointerDown(event: PointerEvent): void {
  if (menu.value === "none") return;
  const target = event.target as HTMLElement | null;
  if (target?.closest(".pl-menu-wrap")) return;
  menu.value = "none";
}

/* 同一路由下换 ?prompt=<id>（组件复用、不会重新挂载）时按新 id 重查。 */
watch(
  () => route.query.prompt,
  async (next) => {
    const id = typeof next === "string" ? next : "";
    if (!id || id === loaded.value?.id) return;
    await loadLibrary();
    const found = library.value.find((item) => item.id === id);
    if (found) usePrompt(found);
  },
);

/* 草稿：离开页面（或重开应用）再回来，内容与状态都还在，除非用户清空。
   切换菜单会卸载本组件，所以状态落到 localStorage（见 lib/promptlab-draft.ts）。 */
watch(
  [text, origin, loaded, loadedBody, saveForm, mode, undoStack],
  () => {
    if (text.value.trim() === "" && !loaded.value) {
      clearPromptLabDraft();
      return;
    }
    savePromptLabDraft({
      text: text.value,
      origin: origin.value,
      loaded: loaded.value,
      loadedBody: loadedBody.value,
      saveForm: { ...saveForm.value },
      mode: mode.value,
      undoStack: [...undoStack.value],
    });
  },
  { deep: true },
);

onMounted(async () => {
  document.addEventListener("pointerdown", onDocPointerDown);
  window.addEventListener("keydown", onDocKeyDown);
  void loadCategories();
  void detectLocalModels();
  const handoff = takePromptLabHandoff();
  if (handoff) {
    setTextSilently(handoff.body);
    origin.value = handoff.body;
    if (handoff.promptId) {
      loaded.value = {
        id: handoff.promptId,
        title: handoff.title,
        category: handoff.category,
        tags: handoff.tags,
      };
      loadedBody.value = handoff.body;
      saveForm.value = {
        title: handoff.title,
        category: handoff.category,
        tags: handoff.tags.join(", "),
        note: "",
      };
    } else {
      saveForm.value = { title: handoff.title, category: handoff.category, tags: handoff.tags.join(", "), note: "" };
    }
    void runReview();
    return;
  }

  // 没有交接内容时，恢复上次离开页面时的草稿（除非用户清空过）。
  const draft = loadPromptLabDraft();
  if (draft) {
    setTextSilently(draft.text);
    origin.value = draft.origin;
    loaded.value = draft.loaded;
    loadedBody.value = draft.loadedBody;
    saveForm.value = draft.saveForm;
    mode.value = draft.mode;
    undoStack.value = draft.undoStack;
    void runReview();
    return;
  }

  const id = typeof route.query.prompt === "string" ? route.query.prompt : "";
  if (!id) return;
  await loadLibrary();
  const found = library.value.find((item) => item.id === id);
  if (found) usePrompt(found);
});

onBeforeUnmount(() => {
  document.removeEventListener("pointerdown", onDocPointerDown);
  window.removeEventListener("keydown", onDocKeyDown);
  // 卸载后不再需要这次防抖体检；不清掉会在组件树之外再发一次请求。
  if (timer) {
    clearTimeout(timer);
    timer = undefined;
  }
});
</script>

<template>
  <div class="view pl-view">
    <ViewHead>
      {{ $t("promptlab.summary") }}
      <template #actions>
        <div class="pl-menu-wrap">
          <button
            class="btn"
            type="button"
            :data-tip="$t('promptlab.load_from_library')"
            @click="toggleMenu('library')"
          >
            <AppIcon name="folder" :size="15" /> {{ $t("promptlab.load_from_library") }}
            <AppIcon name="chevronDown" :size="12" />
          </button>
          <div v-if="menu === 'library'" class="pl-menu">
            <p v-if="!library.length" class="pl-menu-empty">
              {{ $t("promptlab.library_empty") }}<br />{{ $t("promptlab.library_empty_hint") }}
            </p>
            <button
              v-for="item in library"
              :key="item.id"
              class="pl-menu-item"
              type="button"
              @click="usePrompt(item)"
            >
              <b>{{ item.title }}</b>
              <span class="muted">{{ item.category }}</span>
            </button>
          </div>
        </div>

        <div class="pl-menu-wrap">
          <button class="btn" type="button" @click="toggleMenu('sample')">
            <AppIcon name="sparkles" :size="15" /> {{ $t("promptlab.sample") }}
            <AppIcon name="chevronDown" :size="12" />
          </button>
          <div v-if="menu === 'sample'" class="pl-menu">
            <button
              v-for="item in samples"
              :key="item.id"
              class="pl-menu-item"
              type="button"
              @click="useSample(item.id)"
            >
              <b>{{ $t(sampleKey(item.id)) }}</b>
            </button>
          </div>
        </div>

        <button class="btn ghost" type="button" :disabled="isEmpty" @click="clearAll">
          <AppIcon name="trash" :size="15" /> {{ $t("promptlab.clear") }}
        </button>

        <!-- 本地模型：只在本机的 Ollama / llama.cpp / LM Studio 探到模型时才出现下拉 -->
        <div v-if="localAvailable" class="pl-model">
          <span class="pl-model-label">{{ $t("promptlab.local_model") }}</span>
          <select
            class="input pl-model-select"
            :aria-label="$t('promptlab.local_model')"
            :value="joinModelChoice(activeModel.providerId, activeModel.model)"
            @change="onModelSelect"
          >
            <optgroup v-for="provider in localProviders" :key="provider.id" :label="provider.name">
              <option v-for="model in provider.models" :key="model" :value="joinModelChoice(provider.id, model)">
                {{ model }}
              </option>
            </optgroup>
          </select>
        </div>
        <span v-else class="pl-model-off" :data-tip="$t('promptlab.local_model_none_tip')">
          {{ $t("promptlab.local_model_none") }}
        </span>
      </template>
    </ViewHead>

    <div class="pl-body">
      <!-- 左：编辑区 -->
      <section class="pl-editor">
        <div class="pl-editor-head">
          <span class="pl-label">{{ $t("promptlab.editor_label") }}</span>
          <span v-if="loaded" class="badge accent">{{ loaded.title }}</span>
          <div class="grow"></div>
          <span v-if="autoFixable" class="badge dot accent">
            {{ $t("promptlab.fix_available") }} · {{ autoFixable }}
          </span>
        </div>

        <textarea
          v-if="mode === 'origin'"
          ref="textarea"
          class="pl-textarea"
          spellcheck="false"
          :value="text"
          :placeholder="$t('promptlab.editor_placeholder')"
          :aria-label="$t('promptlab.editor_label')"
          @input="onInput"
        ></textarea>

        <pre v-else-if="mode === 'result'" class="pl-result">{{ text }}</pre>

        <div v-else class="pl-diff">
          <p v-if="!diffRows.length || diffSummary.added + diffSummary.removed + diffSummary.changed === 0" class="pl-diff-empty">
            {{ $t("promptlab.diff_empty") }}
          </p>
          <template v-else>
            <p class="pl-diff-summary muted">
              {{ $t("promptlab.diff_summary", { added: diffSummary.added, removed: diffSummary.removed, changed: diffSummary.changed }) }}
              <span class="pl-legend add">+{{ $t("promptlab.diff_added") }}</span>
              <span class="pl-legend remove">−{{ $t("promptlab.diff_removed") }}</span>
              <span class="pl-legend modify">~{{ $t("promptlab.diff_changed") }}</span>
            </p>
            <div
              v-for="(row, index) in diffRows"
              :key="index"
              class="pl-diff-row"
              :class="row.kind"
            >
              <span class="pl-diff-sign">{{ row.kind === "add" ? "+" : row.kind === "remove" ? "−" : row.kind === "modify" ? "~" : " " }}</span>
              <span class="pl-diff-text">{{ row.kind === "modify" ? row.next : row.kind === "add" ? row.next : row.text }}</span>
            </div>
          </template>
        </div>

        <div class="pl-status">
          <div class="pl-views" role="tablist">
            <button
              class="pl-view-tab"
              :class="{ active: mode === 'origin' }"
              type="button"
              role="tab"
              :aria-selected="mode === 'origin'"
              @click="mode = 'origin'"
            >
              {{ $t("promptlab.view_origin") }}
            </button>
            <button
              class="pl-view-tab"
              :class="{ active: mode === 'result' }"
              type="button"
              role="tab"
              :aria-selected="mode === 'result'"
              @click="mode = 'result'"
            >
              {{ $t("promptlab.view_result") }}
            </button>
            <button
              class="pl-view-tab"
              :class="{ active: mode === 'diff' }"
              type="button"
              role="tab"
              :aria-selected="mode === 'diff'"
              @click="mode = 'diff'"
            >
              {{ $t("promptlab.view_diff") }}
            </button>
          </div>
          <div class="grow"></div>
          <span class="pl-stat">{{ $t("promptlab.chars", { count: stats?.chars ?? 0 }) }}</span>
          <span class="pl-stat">{{ $t("promptlab.tokens", { count: stats?.estTokens ?? 0 }) }}</span>
          <button
            class="btn sm pl-template"
            type="button"
            :disabled="isEmpty"
            :data-tip="$t('promptlab.template_tip')"
            @click="reflowTemplate"
          >
            <AppIcon name="layers" :size="13" /> {{ $t("promptlab.template_btn") }}
          </button>
        </div>
      </section>

      <!-- 右：体检结果 -->
      <aside class="pl-side">
        <div class="pl-side-head">
          <span class="pl-label">{{ $t("promptlab.result_title") }}</span>
          <div class="grow"></div>
          <button class="btn sm" type="button" :disabled="isEmpty || !undoStack.length" @click="undo">
            <AppIcon name="refresh" :size="13" /> {{ $t("promptlab.undo") }}
          </button>
          <button class="btn sm primary" type="button" :disabled="isEmpty || autoFixable === 0 || adopting" @click="adoptAll">
            <AppIcon name="check" :size="13" /> {{ $t("promptlab.adopt_all") }}
          </button>
        </div>

        <EmptyState
          v-if="isEmpty"
          icon="sparkles"
          :title="$t('promptlab.empty_title')"
          :desc="$t('promptlab.empty_hint')"
        >
          <p class="pl-empty-extra">
            <b>{{ $t("promptlab.empty_code_title") }}</b>
            {{ $t("promptlab.empty_code_hint") }}
          </p>
        </EmptyState>

        <template v-else-if="hasReview && review">
          <div class="pl-score">
            <div class="pl-score-box" :class="`lv-${review.level.toLowerCase()}`">
              <b>{{ review.score }}</b>
            </div>
            <div class="pl-score-meta">
              <strong>{{ $t("promptlab.score_unit", { score: review.score, level: review.level }) }}</strong>
              <span v-if="potentialGain > 0" class="pl-potential">
                {{ $t("promptlab.potential", { score: review.potential }) }}
                <i>{{ $t("promptlab.potential_gain", { delta: potentialGain }) }}</i>
              </span>
              <span v-else class="muted">{{ $t("promptlab.potential_none") }}</span>
            </div>
          </div>

          <div class="pl-dims">
            <div v-for="dim in dims" :key="dim.key" class="pl-dim">
              <span class="pl-dim-name">{{ $t(dimKey(dim.key)) }}</span>
              <span class="pl-dim-bar"><i :style="{ width: barWidth(dim.got, dim.max) }"></i></span>
              <span class="pl-dim-num mono">{{ dim.got }}/{{ dim.max }}</span>
            </div>
          </div>

          <p class="pl-disclaimer muted">{{ $t("promptlab.disclaimer") }}</p>

          <div v-if="vars.length" class="pl-vars">
            <span class="pl-label">{{ $t("promptlab.vars_title") }}</span>
            <code v-for="v in vars" :key="v" class="pl-var">{{ v }}</code>
          </div>

          <div class="pl-findings-head">
            <span class="pl-label">{{ $t("promptlab.findings_count", { count: findings.length }) }}</span>
          </div>

          <p v-if="!findings.length" class="pl-clean">
            <AppIcon name="checkCircle" :size="15" /> {{ $t("promptlab.findings_empty") }}
          </p>

          <ul v-else class="pl-findings">
            <li
              v-for="finding in findings"
              :key="`${finding.rule}-${finding.occurrence}`"
              class="pl-finding"
              :class="finding.severity"
            >
              <button class="pl-finding-main" type="button" @click="focusFinding(finding)">
                <span class="pl-dot" :class="finding.severity"></span>
                <span class="pl-finding-body">
                  <b>{{ $t(ruleKey(finding.rule, "title")) }}</b>
                  <span class="muted">{{ $t(ruleKey(finding.rule, "why")) }}</span>
                  <code v-if="finding.quote && finding.quote.trim()" class="pl-quote">{{ finding.quote }}</code>
                </span>
              </button>
              <button
                v-if="finding.fix"
                class="btn sm"
                type="button"
                :data-tip="$t('promptlab.adopt')"
                :disabled="adopting"
                @click="adopt(finding)"
              >
                {{ $t("promptlab.adopt") }}
              </button>
              <button
                v-if="canModelRewrite(finding)"
                class="btn sm"
                type="button"
                :data-tip="$t('promptlab.model_rewrite_tip')"
                :disabled="polishing !== ''"
                @click="rewriteWithModel(finding)"
              >
                {{ polishing === findingKey(finding) ? $t("promptlab.model_rewriting") : $t("promptlab.model_rewrite") }}
              </button>
            </li>
          </ul>

          <!-- 可借鉴：体检之后顺带从本地语料里捞回来的 2–3 条；默认折叠成一行，不占问题列表的高度。 -->
          <div v-if="suggestions.length" class="pl-suggest" :class="{ open: suggestOpen }">
            <button
              class="pl-suggest-head"
              type="button"
              :aria-expanded="suggestOpen"
              @click="suggestOpen = !suggestOpen"
            >
              <AppIcon name="chevronDown" :size="12" class="pl-suggest-caret" />
              <span class="pl-label">{{ $t("promptlab.suggest_title") }} · {{ suggestions.length }}</span>
            </button>
            <ul v-if="suggestOpen" class="pl-suggest-list">
              <li v-for="suggestion in suggestions" :key="suggestion.id" class="pl-suggest-item">
                <div class="pl-suggest-top">
                  <span class="pl-badge" :class="suggestion.source">{{ sourceLabel(suggestion.source) }}</span>
                  <button class="pl-suggest-title" type="button" @click="toggleSuggestion(suggestion.id)">
                    {{ suggestion.title }}
                  </button>
                  <span v-if="suggestion.topic" class="pl-topic">{{ topicLabel(suggestion.topic) }}</span>
                  <button class="btn sm" type="button" @click="copySuggestion(suggestion)">
                    {{ $t("promptlab.suggest_copy") }}
                  </button>
                </div>
                <p
                  v-if="suggestion.summary && expandedSuggestion !== suggestion.id"
                  class="pl-suggest-summary muted"
                >
                  {{ suggestion.summary }}
                </p>
                <pre v-if="expandedSuggestion === suggestion.id" class="pl-suggest-body">{{ suggestion.body }}</pre>
              </li>
            </ul>
          </div>
        </template>

        <p v-else-if="unavailable" class="pl-loading muted">{{ $t("promptlab.service_unavailable") }}</p>

        <p v-else class="pl-loading muted">{{ $t("promptlab.reviewing") }}</p>
      </aside>
    </div>

    <!-- 底部动作条 -->
    <div class="pl-actions">
      <button class="btn" type="button" :disabled="isEmpty" @click="copyCurrent">
        <AppIcon name="copy" :size="14" /> {{ $t("promptlab.copy") }}
      </button>
      <button class="btn primary" type="button" :disabled="isEmpty" @click="openSaveDialog">
        <AppIcon name="check" :size="14" />
        {{ canSaveAsVersion ? $t("promptlab.save_new_version") : $t("promptlab.save_as_prompt") }}
      </button>
      <div class="grow"></div>
    </div>

    <!-- 存为提示词 / 保存新版本：弹窗表单，不用下拉菜单 -->
    <Teleport to="body">
      <div v-if="saveOpen" class="overlay" @click.self="closeSaveDialog">
        <div
          ref="savePanel"
          class="modal pl-save-modal"
          role="dialog"
          aria-modal="true"
          :aria-label="canSaveAsVersion ? $t('promptlab.save_new_version') : $t('promptlab.save_as_prompt')"
          tabindex="-1"
        >
          <h3 class="pl-save-title">
            {{ canSaveAsVersion ? $t("promptlab.save_new_version") : $t("promptlab.save_as_prompt") }}
          </h3>
          <template v-if="canSaveAsVersion">
            <label class="pl-field">
              <span>{{ $t("promptlab.save_form_note") }}</span>
              <input v-model="saveForm.note" class="input" :placeholder="$t('promptlab.save_form_note_placeholder')" />
            </label>
            <p v-if="saveUnchanged" class="pl-save-hint muted">
              {{ $t("promptlab.save_unchanged") }}
            </p>
          </template>
          <template v-else>
            <label class="pl-field">
              <span>{{ $t("promptlab.save_form_title") }}</span>
              <input v-model="saveForm.title" class="input" :placeholder="$t('promptlab.save_form_title_placeholder')" />
            </label>
            <div class="pl-field">
              <span>{{ $t("promptlab.save_form_category") }}</span>
              <AppSelect
                v-model="saveForm.category"
                :options="categoryOptions"
                :aria-label="$t('promptlab.save_form_category')"
              />
            </div>
            <label class="pl-field">
              <span>{{ $t("promptlab.save_form_tags") }}</span>
              <input v-model="saveForm.tags" class="input" :placeholder="$t('promptlab.save_form_tags_placeholder')" />
            </label>
          </template>
          <div class="pl-save-actions">
            <button class="btn sm" type="button" @click="closeSaveDialog">
              {{ $t("promptlab.save_cancel") }}
            </button>
            <button class="btn sm primary" type="button" :disabled="saving || saveUnchanged" @click="doSave">
              {{ $t("promptlab.save_confirm") }}
            </button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped src="./PromptLabView.css"></style>
