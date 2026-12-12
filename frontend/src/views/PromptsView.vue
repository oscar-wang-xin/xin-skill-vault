<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 提示词页：分类、搜索、编辑与版本记录。
 * 类名沿用 .view / .view-head / .prompt-layout / .pcat-* / .prompt-card / .pd-* / .pv-* 。
 * 桌面端优先读 Go 服务；浏览器预览或服务不可用时保留示例数据。
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";
import { renderMarkdown } from "@/lib/markdown";

import sampleData, { type PromptCategory, type PromptRecord, type PromptVersion } from "@/lib/sample-data";
import { withBatchProgress } from "@/lib/batch-progress";
import { promptMatches } from "@/lib/prompt-search";
import { extractTemplateVars, fillTemplate } from "@/lib/template-vars";
import { fillTemplateAction } from "@/lib/template-fill";
import { sortPrompts, type PromptSortBy, type SortDir } from "@/lib/prompt-sort";
import { localTime } from "@/lib/time";
import { tagOf } from "@/lib/tags";
import { useFeatureStore } from "@/stores/features";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import PromptTips from "@/components/prompts/PromptTips.vue";
import ViewHead from "@/components/ViewHead.vue";
import ViewSkeleton from "@/components/ViewSkeleton.vue";
import { PROMPT_ROOT } from "@/lib/paths";
import {
  createPrompt,
  createPromptCategory,
  deletePrompt,
  deletePromptCategory,
  deletePromptVersion,
  getAppConfig,
  listPromptCategories,
  listPrompts,
  renamePromptCategory,
  pinPromptVersion,
  pinPrompt,
  updatePrompt,
  exportPrompts,
  importPrompts,
  pickDirectory,
  serviceErrorText,
  openExternalURL,
  type PromptCategoryDTO,
  type PromptDTO,
} from "@/services/vault";

const ui = useUiStore();
const vault = useVault();
/** 内置分类的规范值；界面显示时按语言翻译，存储始终用它。 */
const UNCATEGORIZED = "未分类";

type CatNode = PromptCategory & { depth: number };


const promptRoot = ref(PROMPT_ROOT);
const seedCategories = (): PromptCategory[] => import.meta.env.DEV ? [...sampleData.promptCategoryList] : [];
const seedPrompts = (): PromptRecord[] => import.meta.env.DEV
  ? sampleData.prompts.map((p) => ({
      ...p,
      tags: [...(p.tags || [])],
      versions: (p.versions || []).map((v) => ({ ...v, tags: [...(v.tags || [])] })),
    }))
  : [];
const categoryList = ref<PromptCategory[]>(seedCategories());

/** 本地副本：编辑版本不会污染数据层 */
const list = ref<PromptRecord[]>(seedPrompts());

const toPromptRecord = (dto: PromptDTO): PromptRecord => {
  // 后端时间都是 UTC，统一转成本地时区显示。
  const at = localTime;
  return {
    id: dto.id,
    title: dto.title,
    category: dto.category || UNCATEGORIZED,
    created: at(dto.createdAt),
    body: dto.body,
    tags: [...(dto.tags ?? [])],
    updated: at(dto.updatedAt),
    pinned: dto.pinned,
    pinnedAt: dto.pinnedAt,
    versions: (dto.versions ?? []).map((v) => ({
      tag: v.tag,
      at: at(v.at),
      title: v.title,
      category: v.category || UNCATEGORIZED,
      tags: [...(v.tags ?? [])],
      body: v.body,
      note: v.note,
      pinned: v.pinned,
    })),
  };
};

const toCategory = (dto: PromptCategoryDTO, index: number): PromptCategory => ({
  name: dto.name,
  path: dto.path,
  parent: dto.parent || "",
  order: index,
});

const loadCategories = async () => {
  const data = await listPromptCategories();
  if (data !== null) categoryList.value = data.map(toCategory);
};

/** 顶部页签：我的（本地提示词）与技巧（远程清单）。 */
type PromptTab = "mine" | "tips";
const promptTab = ref<PromptTab>("mine");
const features = useFeatureStore();

// 设置里关闭技巧后，正在技巧页也回到「我的」，避免留下不可见页签的内容。
watch(
  () => features.disablePromptTips,
  (disabled) => {
    if (disabled && promptTab.value === "tips") promptTab.value = "mine";
  },
  { immediate: true },
);

/** 首屏是否还在读提示词；读之前显示占位，避免先闪「这个分类还没有提示词」。 */
const booting = ref(true);

// 连续保存 / 置顶会并发刷新；没有序号时，先发出的旧结果可能后到并覆盖新结果。
let refreshSeq = 0;
const refreshPrompts = async () => {
  const seq = ++refreshSeq;
  try {
    const data = await listPrompts();
    if (data === null || seq !== refreshSeq) return;
    list.value = data.map(toPromptRecord);
    vault.promptsCount = data.length;
    await loadCategories();
  } finally {
    if (seq === refreshSeq) booting.value = false;
  }
};

/** 技巧加入成功后刷新「我的」列表与分类，切回去就能看到。 */
const onTipAdded = () => {
  void refreshPrompts();
};

const loadPromptRoot = async () => {
  const cfg = await getAppConfig();
  if (cfg?.promptRoot) promptRoot.value = cfg.promptRoot;
};

/* ---------- 视图状态 ---------- */
const category = ref("all");
const query = ref("");
const sortBy = ref<PromptSortBy>("updated");
const sortDir = ref<SortDir>("desc");
/** 分类栏宽度：默认值即双击复位值，两者必须一致。 */
const SIDE_W_DEFAULT = 160;
const SIDE_W_MIN = 130;
const SIDE_W_MAX = 360;
const sideW = ref(SIDE_W_DEFAULT);

/** 分类列 / 编辑区左右两栏的可拖拽宽度 */
const splitPct = ref(66);

/* ---------- 编辑器状态 ---------- */
const open = ref(false);
const editId = ref<string | null>(null);
const versionIdx = ref(0);
const closeArmed = ref(false);
const draft = ref({ title: "", category: UNCATEGORIZED, tags: "", body: "" });
const bodyPreview = ref(false);
const previewHtml = computed(() => renderMarkdown(draft.value.body));
const openPreviewLink = async (event: MouseEvent) => {
  const anchor = (event.target as Element | null)?.closest?.("a");
  if (!anchor) return;
  const href = anchor.getAttribute("href") || "";
  event.preventDefault();
  if (/^https?:\/\//i.test(href)) {
    await openExternalURL(href);
  }
};
const bodyEl = ref<HTMLTextAreaElement | null>(null);

/* ---------- 工具 ---------- */
const pad = (n: number) => String(n).padStart(2, "0");
const stamp = () => {
  const d = new Date();
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

const parseTags = (raw: string) =>
  String(raw || "")
    .split(/[,，\s]+/)
    .map((t) => t.trim())
    .filter(Boolean);

/** 分类名是用户数据；只有内置的「未分类」在界面显示时翻译。 */
const categoryLabel = (name: string) => (name === UNCATEGORIZED ? t("prompts.uncategorized") : name || "");
/** 计算、过滤、写回一律用规范值，显示时才翻译 —— 否则英文界面会写进 "Uncategorized"。 */
const categoryOf = (p: PromptRecord) => p.category || UNCATEGORIZED;
const bodyOf = (p: PromptRecord) => p.versions[0]?.body || "";
const versionTagOf = (p: PromptRecord) => p.versions[0]?.tag || "—";
const snippetOf = (text: string) => {
  const chars = Array.from(String(text || ""));
  return chars.length > 20 ? `${chars.slice(0, 20).join("")}…` : chars.join("");
};

/** 分类树：按 parent 递归展开，同一层用 order 再按名称排序 */
const categoryTree = computed<CatNode[]>(() => {
  const known = new Set(categoryList.value.map((c) => c.name));
  const children = new Map<string, typeof categoryList.value>();
  for (const c of categoryList.value) {
    const parent = c.parent && known.has(c.parent) && c.parent !== c.name ? c.parent : "";
    const arr = children.get(parent) || [];
    arr.push(c);
    children.set(parent, arr);
  }
  for (const arr of children.values()) {
    arr.sort((a, b) => (a.order ?? 0) - (b.order ?? 0) || a.name.localeCompare(b.name, "zh-CN"));
  }

  const out: CatNode[] = [];
  const seen = new Set<string>();
  const walk = (parent: string, depth: number) => {
    for (const c of children.get(parent) || []) {
      if (seen.has(c.name)) continue;
      seen.add(c.name);
      out.push({ ...c, depth });
      walk(c.name, depth + 1);
    }
  };
  walk("", 0);
  for (const c of categoryList.value) if (!seen.has(c.name)) out.push({ ...c, depth: 0 });
  return out;
});

/** 编辑器里的分类下拉：全部已知分类 + 未分类 */
const categoryNames = computed<string[]>(() => {
  // 这里必须是规范值，不能放翻译后的显示名，否则「未分类」会出现两次。
  const names = categoryList.value.map((c) => c.name);
  for (const p of list.value) {
    const name = p.category || UNCATEGORIZED;
    if (!names.includes(name)) names.push(name);
  }
  if (!names.includes(UNCATEGORIZED)) names.push(UNCATEGORIZED);
  return names;
});

const counts = computed<Record<string, number>>(() => {
  const map: Record<string, number> = {};
  for (const p of list.value) {
    const key = categoryOf(p);
    map[key] = (map[key] || 0) + 1;
  }
  return map;
});

const visiblePrompts = computed(() => {
  const q = query.value;
  const filtered = list.value.filter((p) => {
    if (category.value !== "all" && categoryOf(p) !== category.value) return false;
    return promptMatches(p, q);
  });

  return sortPrompts(filtered, sortBy.value, sortDir.value, categoryOf);
});

/* ---------- 编辑器 ---------- */
const current = computed<PromptRecord | null>(
  () => list.value.find((p) => p.id === editId.value) || null,
);
const currentVersions = computed<PromptVersion[]>(() => current.value?.versions || []);

const dirty = computed(() => {
  if (!open.value) return false;
  const v = currentVersions.value[versionIdx.value];
  const d = draft.value;
  if (!v) return Boolean(d.title.trim() || d.body.trim());
  // 与后端一致：标题与正文按 trim 后比较。写入时两端都会 trim，
  // 逐字符比较会让末尾多一个换行也一直显示「未保存」。
  return (
    v.title.trim() !== d.title.trim() ||
    (v.category || UNCATEGORIZED) !== (d.category || UNCATEGORIZED) ||
    (v.tags || []).join(",") !== parseTags(d.tags).join(",") ||
    v.body.trim() !== d.body.trim()
  );
});

const draftFromVersion = (p: PromptRecord, idx: number) => {
  const v = p.versions[idx] || p.versions[0];
  draft.value = {
    title: v?.title || p.title,
    category: v?.category || categoryOf(p),
    tags: (v?.tags || p.tags || []).join(", "),
    body: v?.body || "",
  };
  versionIdx.value = p.versions[idx] ? idx : 0;
  closeArmed.value = false;
};

const openEditor = (p: PromptRecord) => {
  editId.value = p.id;
  draftFromVersion(p, 0);
  bodyPreview.value = false;
  open.value = true;
};

const openNew = () => {
  editId.value = null;
  versionIdx.value = 0;
  draft.value = { title: "", category: UNCATEGORIZED, tags: "", body: "" };
  bodyPreview.value = false;
  open.value = true;
  closeArmed.value = false;
};

const loadVersion = (idx: number) => {
  const p = current.value;
  if (!p || !p.versions[idx]) return;
  draftFromVersion(p, idx);
};

const requestClose = () => {
  if (!open.value) return;
  if (dirty.value && !closeArmed.value) {
    closeArmed.value = true;
    ui.toast(t("prompts.there_are_unsaved_changes_clicking_close_again_will_abandon_the_"), "warn");
    return;
  }
  open.value = false;
  editId.value = null;
  bodyPreview.value = false;
  closeArmed.value = false;
};

/** 写入 draft：asNew 为 true 时生成新版本，否则覆盖当前版本 */
const persist = (asNew: boolean): string | null => {
  const title = draft.value.title.trim();
  const body = draft.value.body.trim();
  if (!title || !body) {
    ui.toast(t("prompts.title_and_text_cannot_be_empty"), "warn");
    return null;
  }
  const tags = parseTags(draft.value.tags);
  const cat = draft.value.category || UNCATEGORIZED;
  const at = stamp();

  let p = editId.value ? list.value.find((x) => x.id === editId.value) : null;
  if (!p) {
    p = {
      id: `p${Date.now()}`,
      title,
      category: cat,
      tags,
      // updated 同时是排序字段，必须是时间而不是「刚刚」这类文案。
      updated: at,
      created: at,
      versions: [],
    };
    list.value.unshift(p);
    editId.value = p.id;
  }

  p.title = title;
  p.category = cat;
  p.tags = tags;
  p.updated = at;

  let tag: string;
  if (asNew || !p.versions.length) {
    const maxN = p.versions.reduce(
      (n, v) => Math.max(n, Number.parseInt(String(v.tag).replace(/^v/, ""), 10) || 0),
      0,
    );
    tag = `v${maxN + 1}`;
    p.versions.unshift({
      tag,
      at,
      title,
      category: cat,
      tags: [...tags],
      body,
      note: p.versions.length ? t("prompts.new_version") : t("prompts.first_draft"),
    });
    versionIdx.value = 0;
  } else {
    const v = p.versions[versionIdx.value] || p.versions[0];
    tag = v.tag;
    Object.assign(v, { title, category: cat, tags: [...tags], body, at });
  }

  closeArmed.value = false;
  return tag;
};

/** 保存后把草稿同步成刚写入的内容，避免仍显示「未保存」。 */
const syncDraftAfterSave = (savedId: string, preferTag?: string) => {
  editId.value = savedId;
  const rec = list.value.find((p) => p.id === savedId);
  if (!rec) return;
  const idx = preferTag ? Math.max(0, rec.versions.findIndex((v) => v.tag === preferTag)) : 0;
  draftFromVersion(rec, idx);
};

const saveBusy = ref(false);

/** 保存期间忽略重复触发：双击会把同一个版本写两遍，甚至堆出重复版本。 */
const guardSave = (fn: () => Promise<void>) => async () => {
  if (saveBusy.value) return;
  saveBusy.value = true;
  try {
    await fn();
  } finally {
    saveBusy.value = false;
  }
};

const saveDraftBody = async () => {
  const wasNew = !editId.value;
  // 覆盖保存：目标是当前选中的版本；新建时由 createPrompt 落成 v1。
  const targetTag = currentVersions.value[versionIdx.value]?.tag || "";
  const tag = persist(false);
  if (!tag) return;
  const p = current.value;
  if (p) {
    const saved = wasNew
      ? await createPrompt({ title: p.title, category: p.category, body: draft.value.body.trim(), tags: p.tags })
      : await updatePrompt({
          id: p.id,
          title: p.title,
          category: p.category,
          body: draft.value.body.trim(),
          tags: p.tags,
          tag: targetTag,
          newVersion: false,
          note: t("prompts.save_modifications"),
        });
    if (saved) {
      await refreshPrompts();
      syncDraftAfterSave(saved.id, wasNew ? "" : targetTag);
      ui.toast(t("prompts.saved_as", { tag: wasNew ? saved.versions?.[0]?.tag ?? tag : targetTag || tag }), "ok");
      return;
    }
  }
  if (vault.backendLoaded) {
    await refreshPrompts();
    ui.toast(t("prompts.save_failed", { error: serviceErrorText(t("prompts.backend_is_unavailable")) }), "warn");
    return;
  }
  ui.toast(t("prompts.saved_with_tag", { tag }), "ok");
};

const saveAsNewBody = async () => {
  const wasNew = !editId.value;
  const tag = persist(true);
  if (!tag) return;
  const p = current.value;
  if (p) {
    const saved = wasNew
      ? await createPrompt({ title: p.title, category: p.category, body: draft.value.body.trim(), tags: p.tags })
      : await updatePrompt({
          id: p.id,
          title: p.title,
          category: p.category,
          body: draft.value.body.trim(),
          tags: p.tags,
          newVersion: true,
          note: t("prompts.new_version"),
        });
    if (saved) {
      await refreshPrompts();
      // 新版本排在最前，保存后直接停在它上面。
      syncDraftAfterSave(saved.id, saved.versions?.[0]?.tag);
      ui.toast(t("prompts.saved_new_version", { tag: saved.versions?.[0]?.tag ?? tag }), "ok");
      return;
    }
  }
  if (vault.backendLoaded) {
    await refreshPrompts();
    ui.toast(t("prompts.save_failed", { error: serviceErrorText(t("prompts.backend_is_unavailable")) }), "warn");
    return;
  }
  ui.toast(t("prompts.saved_new_version", { tag }), "ok");
};

const saveDraft = guardSave(saveDraftBody);
const saveAsNew = guardSave(saveAsNewBody);

/**
 * 刷新后把选中版本重新对齐到某个 tag。
 *
 * 置顶只改动顺序，不动草稿内容：直接 rebuild 草稿会把编辑器里
 * 未保存的修改静默冲掉。
 */
const realignVersion = (id: string, tag: string) => {
  const rec = list.value.find((p) => p.id === id);
  if (!rec) return;
  const idx = rec.versions.findIndex((v) => v.tag === tag);
  if (idx >= 0) versionIdx.value = idx;
};

/**
 * 置顶/取消置顶某个版本。
 *
 * 置顶版本是卡片的默认展示内容，也排在版本列表最前；
 * 同一提示词只保留一个置顶，后端设置新置顶时会清掉旧的。
 */
const pinVersion = async (v: PromptVersion) => {
  const p = current.value;
  if (!p) return;
  // 记住当前正在编辑的版本；置顶只改顺序，草稿保持原样。
  const editingTag = currentVersions.value[versionIdx.value]?.tag || "";
  const next = !v.pinned;
  const saved = await pinPromptVersion({ promptId: p.id, tag: v.tag, pinned: next });
  if (!saved) {
    ui.toast(t("prompts.pin_failed", { error: serviceErrorText(t("prompts.backend_is_unavailable")) }), "warn");
    return;
  }
  await refreshPrompts();
  if (editingTag) realignVersion(saved.id, editingTag);
  ui.toast(next ? t("prompts.pinned_version", { tag: v.tag }) : t("prompts.unpinned_version", { tag: v.tag }), "ok");
};

/**
 * 置顶/取消置顶一张提示词卡片。
 *
 * 同一时间只有一个置顶，设置新的时后端会清掉旧的；
 * 排序里置顶固定在最前，取消后回到原来的排序位置。
 */
const pinCard = async (p: PromptRecord) => {
  const next = !p.pinned;
  const saved = await pinPrompt({ id: p.id, pinned: next });
  if (!saved) {
    ui.toast(t("prompts.pin_failed", { error: serviceErrorText(t("prompts.backend_is_unavailable")) }), "warn");
    return;
  }
  await refreshPrompts();
  // 卡片置顶只影响列表顺序，不重建草稿 —— 编辑器里可能有未保存的修改。
  ui.toast(next ? t("prompts.pinned_card", { title: p.title }) : t("prompts.unpinned_card", { title: p.title }), "ok");
};

const deleteCurrentPrompt = async () => {
  const p = current.value;
  if (!p) return;
  if (!(await confirmAction(t("prompts.confirm_delete_prompt", { title: p.title }), {
    title: t("prompts.delete_prompt_words"),
    confirmText: t("prompts.delete"),
    tone: "danger",
  }))) return;
  const ok = await deletePrompt(p.id);
  if (!ok) {
    ui.toast(t("prompts.delete_failed", { error: serviceErrorText(t("prompts.the_backend_is_unavailable_or_the_prompt_word_does_not_exist")) }), "warn");
    return;
  }
  list.value = list.value.filter((item) => item.id !== p.id);
  open.value = false;
  editId.value = null;
  ui.toast(t("prompts.deleted_prompt", { title: p.title }), "ok");
};

const deleteVersion = async () => {
  const p = current.value;
  if (!p || p.versions.length <= 1) {
    ui.toast(t("prompts.keep_at_least_one_version"), "warn");
    return;
  }
  const removed = p.versions[versionIdx.value];
  if (!removed) return;
  const saved = await deletePromptVersion({ promptId: p.id, tag: removed.tag });
  if (saved) {
    const mapped = toPromptRecord(saved);
    list.value = list.value.map((item) => (item.id === mapped.id ? mapped : item));
    draftFromVersion(mapped, 0);
    ui.toast(t("prompts.version_deleted", { tag: removed.tag }), "ok");
    return;
  }
  p.versions.splice(versionIdx.value, 1);
  versionIdx.value = Math.min(versionIdx.value, p.versions.length - 1);
  draftFromVersion(p, versionIdx.value);
  ui.toast(t("prompts.version_deleted", { tag: removed.tag }), "ok");
};

/** 写剪贴板；返回是否成功 —— 失败时界面不能再提示「已复制」。 */
const copyText = async (text: string): Promise<boolean> => {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      return false;
    }
  }
  const ta = document.createElement("textarea");
  ta.value = text;
  document.body.appendChild(ta);
  ta.select();
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch {
    // 抛错时按失败处理，ok 保持 false。
  }
  ta.remove();
  return ok;
};

/* ---------- 导入 / 导出 ---------- */
const exporting = ref(false);
const importing = ref(false);

/** 导出当前分类（或全部）的全部版本文件。 */
const exportPromptsRun = async () => {
  if (exporting.value) return;
  exporting.value = true;
  try {
    const dir = await pickDirectory("prompt-export");
    if (!dir) return;
    const res = await exportPrompts({
      dir,
      category: category.value === "all" ? "" : category.value,
    });
    if (!res) {
      ui.toast(t("prompts.export_failed"), "warn");
      return;
    }
    ui.toast(t("prompts.exported_prompts", { count: res.count, path: res.path || dir }), "ok");
  } finally {
    exporting.value = false;
  }
};

/** 从一个目录导入提示词；ID 冲突会换新 ID，内容相同则跳过。 */
const importPromptsRun = async () => {
  if (importing.value) return;
  importing.value = true;
  try {
    const dir = await pickDirectory("prompt-import");
    if (!dir) return;
    const res = await withBatchProgress(t("prompts.import_prompts"), () => importPrompts(dir));
    if (!res) {
      ui.toast(t("prompts.import_failed"), "warn");
      return;
    }
    await refreshPrompts();
    const failed = res.failed?.length ?? 0;
    ui.toast(
      t("prompts.imported_prompts", { imported: res.imported, skipped: res.skipped, failed }),
      failed ? "warn" : "ok",
    );
  } finally {
    importing.value = false;
  }
};

/**
 * 复制正文；含 {{变量}} 时先弹窗填值。
 *
 * 填完仍为空的变量保留原样，方便下次继续填。
 */
const copyBody = async (body: string): Promise<"copied" | "canceled" | "failed"> => {
  let text = body;
  const vars = extractTemplateVars(body);
  if (vars.length) {
    const values = await fillTemplateAction(t("prompts.fill_template"), vars, t("prompts.fill_template_hint"));
    if (!values) return "canceled"; // 取消不复制，也不提示失败
    text = fillTemplate(body, values);
  }
  return (await copyText(text)) ? "copied" : "failed";
};

const copyDraft = async () => {
  const result = await copyBody(draft.value.body);
  if (result === "canceled") return;
  ui.toast(
    result === "copied" ? t("prompts.the_current_version_text_has_been_copied") : t("prompts.copy_failed"),
    result === "copied" ? "ok" : "warn",
  );
};

const copyCurrent = async (p: PromptRecord) => {
  const result = await copyBody(bodyOf(p));
  if (result === "canceled") return;
  ui.toast(
    result === "copied"
      ? t("prompts.copied", { title: p.title, tag: versionTagOf(p) })
      : t("prompts.copy_failed"),
    result === "copied" ? "ok" : "warn",
  );
};

/** Markdown 工具栏：直接改 textarea 的选区，再同步回 draft */
const applyMd = (kind: string) => {
  const ta = bodyEl.value;
  if (!ta) return;
  const NL = "\n";
  const start = ta.selectionStart;
  const end = ta.selectionEnd;
  const sel = ta.value.slice(start, end);
  const wrap = (a: string, b: string, holder: string) =>
    ta.setRangeText(a + (sel || holder) + b, start, end, "end");

  if (kind === "bold") wrap("**", "**", t("prompts.text"));
  else if (kind === "italic") wrap("*", "*", t("prompts.text"));
  else if (kind === "code") wrap("`", "`", "code");
  else if (kind === "link") wrap("[", "](url)", t("prompts.text"));
  else if (kind === "codeblock") ta.setRangeText(`${NL}\`\`\`${NL}${sel || "code"}${NL}\`\`\`${NL}`, start, end, "end");
  else {
    const lineStart = ta.value.lastIndexOf(NL, Math.max(0, start - 1)) + 1;
    const prefix = ({ h2: "## ", ul: "- ", ol: "1. ", quote: "> " } as Record<string, string>)[kind] || "";
    ta.setRangeText(prefix, lineStart, lineStart, "end");
  }

  draft.value.body = ta.value;
  ta.focus();
};

/* ---------- 分类动作 ---------- */
const editCategory = async (c: CatNode) => {
  const raw = await promptAction({
    title: t("prompts.rename_category"),
    message: t("prompts.rename_category_message", { name: c.name }),
    label: t("prompts.category_name"),
    value: c.name,
    placeholder: t("prompts.support_parent_child"),
    maxLength: 80,
  });
  if (raw === null || raw.trim() === c.name) return;
  const next = raw.trim();
  const data = await renamePromptCategory({ name: c.name, newName: next.trim() });
  if (data === null) {
    ui.toast(t("prompts.rename_failed_the_target_category_already_exists_or_the_director"), "warn");
    return;
  }
  categoryList.value = data.map(toCategory);
  if (category.value === c.name) category.value = next.trim();
  // 分类名是写进每个版本文件的，改完要让提示词列表跟上，否则卡片还显示旧名。
  await refreshPrompts();
  ui.toast(t("prompts.renamed", { name: next.trim() }), "ok");
};

const addCategory = async (selectForDraft = false) => {
  const raw = await promptAction({
    title: t("prompts.new_category"),
    message: t("prompts.support_using_parent_child_to_create_hierarchical_classification"),
    label: t("prompts.category_name"),
    placeholder: t("prompts.for_example_writing_long_article"),
    maxLength: 80,
  });
  if (!raw) return;
  const name = raw.trim();
  const data = await createPromptCategory(name);
  if (data === null) {
    ui.toast(t("prompts.failed_to_create_a_new_category_the_category_already_exists_or_t"), "warn");
    return;
  }
  categoryList.value = data.map(toCategory);
  if (selectForDraft) draft.value.category = name;
  ui.toast(t("prompts.category_created", { name }), "ok");
};

const deleteCategory = async (c: CatNode) => {
  if (!(await confirmAction(t("prompts.confirm_delete_category", { name: c.name }), {
    title: t("prompts.delete_category"),
    confirmText: t("prompts.delete"),
    tone: "danger",
  }))) return;
  const data = await deletePromptCategory(c.name);
  if (data === null) {
    ui.toast(t("prompts.there_are_prompt_words_in_the_category_and_cannot_be_deleted"), "warn");
    return;
  }
  categoryList.value = data.map(toCategory);
  if (category.value === c.name) category.value = "all";
  ui.toast(t("prompts.category_deleted", { name: c.name }), "ok");
};

/* ---------- 列宽拖拽 ---------- */
const dragX = (e: PointerEvent, onMove: (ev: PointerEvent) => void) => {
  e.preventDefault();
  const move = (ev: PointerEvent) => onMove(ev);
  // pointercancel 也要解绑：拖动中被系统打断（切窗口、触控中断）不会发 pointerup。
  const up = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
    window.removeEventListener("pointercancel", up);
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
  window.addEventListener("pointercancel", up);
};

const startSideDrag = (e: PointerEvent) => {
  const startX = e.clientX;
  const startW = sideW.value;
  dragX(e, (ev) => {
    sideW.value = Math.min(SIDE_W_MAX, Math.max(SIDE_W_MIN, startW + (ev.clientX - startX)));
  });
};

const startSplitDrag = (e: PointerEvent) => {
  const host = (e.currentTarget as HTMLElement).parentElement;
  if (!host) return;
  const rect = host.getBoundingClientRect();
  dragX(e, (ev) => {
    const pct = ((ev.clientX - rect.left) / rect.width) * 100;
    splitPct.value = Math.min(80, Math.max(38, pct));
  });
};

/* ---------- 键盘 ---------- */
const onKey = (e: KeyboardEvent) => {
  if (e.key === "Escape" && open.value) requestClose();
};
onMounted(() => {
  window.addEventListener("keydown", onKey);
  void (async () => {
    await loadPromptRoot();
    await refreshPrompts();
  })();
});
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));
</script>

<template>
  <div class="view">
    <!-- 提示词页第一层控制：我的 / 技巧，固定在页面最顶部 -->
    <div class="prompt-tabbar">
      <div class="prompt-tabs" role="tablist" :aria-label="$t('prompts.prompt_views')">
        <button
          class="prompt-tab"
          :class="{ active: promptTab === 'mine' }"
          type="button"
          role="tab"
          :aria-selected="promptTab === 'mine'"
          @click="promptTab = 'mine'"
        >
          <AppIcon name="file" :size="13" /> {{ $t("prompts.mine") }}
        </button>
        <button
          v-if="!features.disablePromptTips"
          class="prompt-tab"
          :class="{ active: promptTab === 'tips' }"
          type="button"
          role="tab"
          :aria-selected="promptTab === 'tips'"
          @click="promptTab = 'tips'"
        >
          <AppIcon name="sparkles" :size="13" /> {{ $t("prompts.tips") }}
        </button>
      </div>
    </div>

    <!-- 技巧页：远程清单，可一键加入「我的」 -->
    <PromptTips v-if="promptTab === 'tips' && !features.disablePromptTips" :on-added="onTipAdded" />

    <template v-else>
      <ViewHead>
        {{ $t("prompts.list_summary", { count: list.length }) }}
        <template #actions>
          <button
            class="btn primary"
            type="button"
            :data-tip="$t('prompts.create_a_new_prompt_word_and_save_it_for_the_first_time_to_gener')"
            @click="openNew"
          >
            <AppIcon name="plus" :size="15" /> {{ $t("prompts.new_prompt_word") }}
          </button>
        </template>
      </ViewHead>

      <div class="prompt-layout" :style="{ '--prompt-side-w': `${sideW}px` }">
          <aside class="prompt-side">
            <div class="prompt-side-head">
              <span class="prompt-side-label">{{ $t("prompts.category") }}</span>
            </div>

          <ViewSkeleton
            v-if="booting"
            variant="rows"
            :count="4"
            class="pcat-boot"
            :label="$t('prompts.loading_categories')"
          />

          <div
            v-if="!booting"
            class="pcat-item fixed"
            :class="{ active: category === 'all' }"
            :data-tip="$t('prompts.show_all_prompt_words')"
            @click="category = 'all'"
          >
            <span class="pcat-name">{{ $t("prompts.all") }}</span>
            <i>{{ list.length }}</i>
          </div>

          <div v-if="!booting" class="pcat-list">
            <div
              v-for="c in categoryTree"
              :key="c.name"
              class="pcat-item"
              :class="{ active: category === c.name }"
              :style="{ paddingLeft: `${8 + c.depth * 14}px` }"
              :data-tip="$t('prompts.category_dir_tip', { path: c.path })"
              @click="category = c.name"
            >
              <div class="pcat-main">
                <span class="pcat-name">
                  <span v-if="c.depth" class="pcat-branch">└</span>{{ categoryLabel(c.name) }}
                </span>
              </div>
              <i>{{ counts[c.name] || 0 }}</i>
              <button
                class="pcat-edit"
                type="button"
                :data-tip="$t('prompts.edit_category')"
                @click.stop="editCategory(c)"
                :aria-label="$t('prompts.edit_category')">
                <AppIcon name="settings" :size="12" />
              </button>
              <button
                class="pcat-edit pcat-del"
                type="button"
                :data-tip="$t('prompts.delete_empty_categories')"
                @click.stop="deleteCategory(c)"
                :aria-label="$t('prompts.delete_category')">
                <AppIcon name="trash" :size="12" />
              </button>
            </div>
          </div>

          <button class="pcat-add" type="button" :data-tip="$t('prompts.create_a_new_category_and_specify_the_parent_and_save_directory')" @click="addCategory()">
            <AppIcon name="plus" :size="13" /> {{ $t("prompts.add_categories") }}
          </button>
        </aside>

        <div
          class="prompt-resizer"
          :data-tip="$t('prompts.drag_to_adjust_the_width_of_the_category_column_double_click_to_')"
          @pointerdown="startSideDrag"
          @dblclick="sideW = SIDE_W_DEFAULT"
        ></div>

        <section class="prompt-main">
          <div class="prompt-toolbar">
            <div class="input-wrap prompt-search">
              <AppIcon name="search" :size="14" />
              <input v-model="query" class="input" :placeholder="$t('prompts.search_title_text_or_tags')" />
            </div>
            <span class="muted prompt-count">{{ $t("prompts.item_count", { count: visiblePrompts.length }) }}</span>
            <div class="grow"></div>

            <button
              class="icon-btn sm"
              type="button"
              :disabled="exporting"
              :data-tip="$t('prompts.export_prompts_tip')"
              :aria-label="$t('prompts.export_prompts')"
              @click="exportPromptsRun"
            >
              <AppIcon name="download" :size="14" />
            </button>
            <button
              class="icon-btn sm"
              type="button"
              :disabled="importing"
              :data-tip="$t('prompts.import_prompts_tip')"
              :aria-label="$t('prompts.import_prompts')"
              @click="importPromptsRun"
            >
              <AppIcon name="upload" :size="14" />
            </button>

            <select v-model="sortBy" class="input prompt-sort" :data-tip="$t('prompts.sort_field')">
              <option value="updated">{{ $t("prompts.update_time") }}</option>
              <option value="created">{{ $t("prompts.creation_time") }}</option>
              <option value="name">{{ $t("prompts.name") }}</option>
              <option value="category">{{ $t("prompts.category") }}</option>
            </select>
            <button
              class="btn sort-dir"
              :class="sortDir"
              type="button"
              :data-tip="$t('prompts.switch_forward_reverse_order')"
              @click="sortDir = sortDir === 'asc' ? 'desc' : 'asc'"
                :aria-label="$t('prompts.switch_forward_reverse_order')">
              <AppIcon name="chevronDown" :size="12" /> {{ sortDir === "asc" ? $t("prompts.sort_asc") : $t("prompts.sort_desc") }}
            </button>
          </div>

          <div class="prompt-grid prompt-grid-inner">
            <ViewSkeleton
              v-if="booting"
              variant="cards"
              :count="6"
              class="empty-span"
              :label="$t('prompts.loading_prompts')"
            />
            <div
              v-for="p in visiblePrompts"
              :key="p.id"
              class="prompt-card"
              :class="{ pinned: p.pinned }"
              :data-tip="$t('prompts.open_editing')"
              @click="openEditor(p)"
            >
              <div class="pc-head">
                <div class="pc-title">{{ p.title }}</div>
                <span class="badge outline">{{ categoryLabel(categoryOf(p)) }}</span>
                <button
                  class="pc-pin"
                  :class="{ on: p.pinned }"
                  type="button"
                  :aria-pressed="!!p.pinned"
                  :data-tip="p.pinned ? $t('prompts.unpin_card_tip') : $t('prompts.pin_card_tip')"
                  :aria-label="p.pinned ? $t('prompts.unpin') : $t('prompts.pin')"
                  @click.stop="pinCard(p)"
                >
                  <AppIcon name="pin" :size="12" />
                </button>
              </div>
              <div class="pc-body">{{ bodyOf(p) }}</div>
              <div class="rowflex pc-tags">
                <span
                  v-for="tag in p.tags"
                  :key="tag"
                  class="tag"
                  :style="{ '--tag-c': tagOf(tag).color }"
                  :data-tip="$t('prompts.tags_tip', { tag })"
                >{{ tagOf(tag).name }}</span>
              </div>
              <div class="pc-foot">
                <span class="badge outline" :data-tip="$t('prompts.versions_tip', { count: p.versions.length })">{{ versionTagOf(p) }}</span>
                <span class="muted pc-time">{{ p.updated }}</span>
                <div class="grow"></div>
                <button class="btn sm" type="button" :data-tip="$t('prompts.copy_the_text_of_the_current_version')" @click.stop="copyCurrent(p)">
                  <AppIcon name="copy" :size="12" /> {{ $t("prompts.copy") }}
                </button>
              </div>
            </div>

            <EmptyState
              v-if="!booting && !visiblePrompts.length"
              class="empty-span"
              icon="sparkles"
              :title="$t('prompts.there_is_no_prompt_word_for_this_category')"
              :desc="$t('prompts.empty_desc')"
            >
              <button class="btn sm empty-action" type="button" :data-tip="$t('prompts.create_a_new_prompt_word_under_this_category')" @click="openNew">
                <AppIcon name="plus" :size="12" /> {{ $t("prompts.new_prompt_word") }}
              </button>
            </EmptyState>
          </div>
        </section>
        </div>
    </template>

    <Teleport to="body">
      <aside v-if="open" class="prompt-drawer" role="dialog" :aria-label="$t('prompts.prompt_word_editor')">
        <div class="pd-head">
          <div class="pd-title">
            <h3>{{ current ? $t("prompts.edit_prompt") : $t("prompts.new_prompt") }}</h3>
            <span class="pd-file" :data-tip="$t('prompts.each_version_is_saved_as_an_independent_markdown_document_md')">
              <AppIcon name="file" :size="10" /> .md
            </span>
            <span class="pd-dirty" :class="{ on: dirty }">{{ dirty ? $t("prompts.dirty") : $t("prompts.saved_state") }}</span>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('prompts.close_editor')" @click="requestClose" :aria-label="$t('prompts.close_editor')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>

        <div class="pd-body" :style="{ '--prompt-split': `${splitPct}%` }">
          <div class="pd-left">
            <div class="pd-version-bar">
              <span class="badge accent">{{ currentVersions[versionIdx]?.tag || $t("prompts.version_new") }}</span>
              <span class="muted">
                {{ $t("prompts.version_position", { current: currentVersions.length ? versionIdx + 1 : 0, total: currentVersions.length }) }}
              </span>
              <div class="grow"></div>
              <span class="muted mono pd-stamp">{{ currentVersions[versionIdx]?.at || "" }}</span>
            </div>

            <div class="pd-field">
              <label>{{ $t("prompts.title") }}</label>
              <input v-model="draft.title" class="input" :placeholder="$t('prompts.give_this_prompt_word_a_name')" />
            </div>

            <div class="pd-row">
              <div class="pd-field">
                <label>{{ $t("prompts.category") }}</label>
                <div class="pd-cat-picker">
                  <select v-model="draft.category" class="input">
                    <option v-for="c in categoryNames" :key="c" :value="c">{{ categoryLabel(c) }}</option>
                  </select>
                  <button
                    class="icon-btn sm"
                    type="button"
                    :data-tip="$t('prompts.new_category')"
                    :aria-label="$t('prompts.new_category')"
                    @click="addCategory(true)"
                  >
                    <AppIcon name="plus" :size="14" />
                  </button>
                </div>
              </div>
              <div class="pd-field">
                <label>{{ $t("prompts.tag") }}</label>
                <input v-model="draft.tags" class="input" :placeholder="$t('prompts.separate_by_commas')" />
              </div>
            </div>

            <div class="pd-field pd-body-field">
              <div class="pd-content-head">
                <label>{{ $t("prompts.content") }}</label>
                <div class="pd-content-actions">
                  <button class="btn sm ghost" type="button" :data-tip="$t('prompts.copy_the_content_of_the_current_version')" @click="copyDraft">
                    <AppIcon name="copy" :size="12" /> {{ $t("prompts.copy") }}
                  </button>
                  <div class="md-view-switch" role="group" :aria-label="$t('prompts.edit_preview')">
                    <button type="button" :class="{ active: !bodyPreview }" @click="bodyPreview = false">
                      <AppIcon name="edit" :size="11" />{{ $t("prompts.edit") }}
                    </button>
                    <button type="button" :class="{ active: bodyPreview }" @click="bodyPreview = true">
                      <AppIcon name="eye" :size="11" />{{ $t("prompts.preview") }}
                    </button>
                  </div>
                </div>
              </div>
              <div v-if="!bodyPreview" class="md-toolbar">
                <template v-if="!bodyPreview">
                  <button class="md-btn" type="button" :data-tip="$t('prompts.bold_text')" @click="applyMd('bold')">B</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.italic_text')" @click="applyMd('italic')"><i>I</i></button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.secondary_title')" @click="applyMd('h2')">H2</button>
                  <span class="md-sep"></span>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.unordered_list')" @click="applyMd('ul')">{{ $t("prompts.list") }}</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.ordered_list')" @click="applyMd('ol')">{{ $t("prompts.1_list") }}</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.quote')" @click="applyMd('quote')">&gt;</button>
                  <span class="md-sep"></span>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.inline_code')" @click="applyMd('code')">&lt;/&gt;</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.code_blocks')" @click="applyMd('codeblock')">```</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.link_text_url')" @click="applyMd('link')">🔗</button>
                </template>
              </div>
              <textarea
                v-if="!bodyPreview"
                ref="bodyEl"
                v-model="draft.body"
                class="pd-textarea"
                :placeholder="$t('prompts.support_markdown_write_down_the_content_of_the_prompt_word')"
              ></textarea>
              <div v-else class="pd-preview" :aria-label="$t('prompts.markdown_preview')" @click="openPreviewLink">
                <div v-if="draft.body.trim()" class="pd-preview-body" v-html="previewHtml"></div>
                <div v-else class="pd-preview-empty">{{ $t("prompts.there_is_no_content_yet_switch_back_to_editing_and_start_writing") }}</div>
              </div>
            </div>

            <div class="pd-foot">
              <button
                v-if="current"
                class="btn danger"
                type="button"
                :data-tip="$t('prompts.delete_the_entire_prompt_word_and_all_versions')"
                @click="deleteCurrentPrompt"
              >
                <AppIcon name="trash" :size="12" /> <span>{{ $t("prompts.delete_prompt_words") }}</span>
              </button>
              <button
                v-if="current"
                class="btn ghost"
                type="button"
                :disabled="currentVersions.length <= 1"
                :data-tip="currentVersions.length <= 1 ? $t('prompts.tip_keep_one') : $t('prompts.tip_delete_version')"
                @click="deleteVersion"
              >
                <AppIcon name="trash" :size="12" /> <span>{{ $t("prompts.delete_current_version") }}</span>
              </button>
              <button class="btn" type="button" :disabled="saveBusy" :data-tip="$t('prompts.generate_a_new_version_retain_history')" @click="saveAsNew">
                <AppIcon name="plus" :size="12" /> <span>{{ $t("prompts.save_as_new_version") }}</span>
              </button>
              <div class="grow"></div>
              <button class="btn primary" type="button" :disabled="saveBusy" :data-tip="$t('prompts.overwrite_the_currently_selected_version')" @click="saveDraft">
                {{ $t("prompts.save") }}
              </button>
            </div>
          </div>

          <div
            class="pd-splitter"
            :data-tip="$t('prompts.drag_to_adjust_the_left_and_right_width_double_click_to_reset')"
            @pointerdown="startSplitDrag"
            @dblclick="splitPct = 66"
          ></div>

          <div class="pd-right">
            <div class="pd-right-head">{{ $t("prompts.version_history") }} <span>{{ currentVersions.length }}</span></div>
            <div class="pv-list">
              <div
                v-for="(v, i) in currentVersions"
                :key="`${v.tag}-${v.at}`"
                class="pv-row"
                :class="{ active: i === versionIdx, pinned: v.pinned }"
              >
                <button class="pv-item" type="button" @click="loadVersion(i)">
                  <div class="pv-top">
                    <b>{{ v.tag }}</b>
                    <span>{{ v.title || draft.title || $t("prompts.untitled") }}</span>
                    <em>{{ categoryLabel(v.category || UNCATEGORIZED) }}</em>
                  </div>
                  <div class="pv-snippet">{{ snippetOf(v.body) }}</div>
                  <div class="pv-meta">
                    {{ (v.tags || []).map((t) => `#${t}`).join(" ") }}<span>{{ v.at }}</span>
                  </div>
                </button>
                <button
                  class="pv-pin"
                  :class="{ on: v.pinned }"
                  type="button"
                  :aria-pressed="!!v.pinned"
                  :data-tip="v.pinned ? $t('prompts.unpin_tip') : $t('prompts.pin_tip')"
                  :aria-label="v.pinned ? $t('prompts.unpin') : $t('prompts.pin')"
                  @click="pinVersion(v)"
                >
                  <AppIcon name="pin" :size="12" />
                </button>
              </div>
              <EmptyState v-if="!currentVersions.length" class="empty-tight" :desc="$t('prompts.versions_created_hint')" />
            </div>
          </div>
        </div>
      </aside>
    </Teleport>
  </div>
</template>

<style scoped>
/* 顶级页签：与资源页完全一致的胶囊轨道，切换「我的 / 技巧」 */
.prompt-tabbar {
  flex: none;
  padding: 10px 20px 0;
}

.prompt-tabs {
  display: inline-flex;
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--border-soft);
  border-radius: 12px;
  background: var(--panel-3);
  box-shadow: inset 0 1px 2px rgb(16 18 22 / 5%);
}

.prompt-tab {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 28px;
  padding: 0 14px;
  border: 1px solid transparent;
  border-radius: 12px;
  color: var(--text-3);
  font-size: 11.5px;
  font-weight: 500;
  white-space: nowrap;
  transition: background var(--dur) var(--ease), color var(--dur) var(--ease), box-shadow var(--dur) var(--ease);
}

.prompt-tab :deep(svg) {
  opacity: 0.62;
  flex: none;
}

.prompt-tab:hover:not(.active) {
  color: var(--text-2);
  background: color-mix(in oklab, var(--panel) 58%, transparent);
}

.prompt-tab.active {
  color: var(--text);
  border-color: var(--border-soft);
  background: linear-gradient(180deg, color-mix(in oklab, var(--panel) 88%, #fff), var(--panel));
  box-shadow:
    0 2px 5px -3px rgb(16 18 22 / 35%),
    inset 0 1px 0 rgb(255 255 255 / 95%);
}

.prompt-tab.active :deep(svg) {
  opacity: 1;
  color: var(--accent);
}

/* .input-wrap 里的搜索图标：AppIcon 外面还有一层 span，需重新定位 */
.input-wrap > .ico {
  position: absolute;
  left: 9px;
  color: var(--text-3);
  pointer-events: none;
}

.empty {
  padding: 40px 20px;
}

/* 卡片：标签行与时间；标签行要换行且贴紧上一行 */
.pc-tags {
  flex-wrap: wrap;
  gap: 4px;
}

.pc-time {
  font-size: 10px;
}

/* 工具条：搜索框、结果计数、排序下拉 */
.prompt-search {
  width: 240px;
}

.prompt-count {
  font-size: 10.5px;
}

.prompt-sort {
  width: 110px;
  height: 28px;
}

/* 编辑器版本条上的时间戳 */
.pd-stamp {
  font-size: 9.5px;
}

/* 空状态：网格里横向铺满 / 版本历史里更紧凑 */
.empty-span {
  grid-column: 1/-1;
}

/* 分类侧栏的占位：与 .pcat-item 同高，加载完成后不跳动 */
.pcat-boot {
  padding: 2px 4px;
}

.pcat-boot :deep(.vs-row) {
  padding: 8px 6px;
  border: 0;
  background: transparent;
  box-shadow: none;
}

.empty.empty-tight {
  padding: 24px;
}

.empty-action {
  margin-top: 10px;
}

.pd-cat-picker {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}

.pd-cat-picker select {
  flex: 1;
  min-width: 0;
}

.pd-cat-picker .icon-btn {
  flex: none;
}

/* 编辑 / 预览切换与 Markdown 预览 */
.pd-content-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

.md-view-switch {
  display: flex;
  align-items: center;
  gap: 1px;
  padding: 2px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--panel);
}

.md-view-switch button {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 20px;
  padding: 0 7px;
  border-radius: 4px;
  color: var(--text-3);
  font-size: 10px;
}

.md-view-switch button:hover {
  color: var(--text);
  background: var(--panel-2);
}

.md-view-switch button.active {
  color: var(--accent);
  background: var(--accent-soft);
}

.pd-preview {
  flex: 1;
  min-height: 240px;
  overflow: auto;
  padding: 14px 16px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--panel);
}

.pd-preview-body {
  color: var(--text);
  font-size: 12.5px;
  line-height: 1.75;
  overflow-wrap: anywhere;
}

.pd-preview-body :deep(h1),
.pd-preview-body :deep(h2),
.pd-preview-body :deep(h3) {
  margin: 16px 0 8px;
  color: var(--text);
  line-height: 1.35;
}

.pd-preview-body :deep(h1) { font-size: 18px; }
.pd-preview-body :deep(h2) { font-size: 15px; }
.pd-preview-body :deep(h3) { font-size: 13px; }
.pd-preview-body :deep(h1:first-child),
.pd-preview-body :deep(h2:first-child),
.pd-preview-body :deep(h3:first-child) { margin-top: 0; }

.pd-preview-body :deep(p) { margin: 0 0 10px; }
.pd-preview-body :deep(ul),
.pd-preview-body :deep(ol) { margin: 0 0 10px; padding-left: 20px; }
.pd-preview-body :deep(li) { margin: 3px 0; }
.pd-preview-body :deep(blockquote) {
  margin: 0 0 10px;
  padding: 4px 10px;
  border-left: 2px solid var(--border-strong);
  color: var(--text-2);
}

.pd-preview-body :deep(a) {
  color: var(--accent);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.pd-preview-body :deep(code) {
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--panel-3);
  font-family: var(--mono);
  font-size: 11px;
}

.pd-preview-body :deep(pre) {
  margin: 0 0 10px;
  overflow: auto;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--panel-2);
}

.pd-preview-body :deep(pre code) {
  padding: 0;
  background: transparent;
  font-size: 11px;
  line-height: 1.65;
}

.pd-preview-body :deep(table) {
  width: 100%;
  margin: 0 0 10px;
  border-collapse: collapse;
  font-size: 11.5px;
}

.pd-preview-body :deep(th),
.pd-preview-body :deep(td) {
  padding: 5px 7px;
  border: 1px solid var(--border);
  text-align: left;
}

.pd-preview-body :deep(th) { background: var(--panel-2); }

.pd-preview-body :deep(hr) {
  margin: 14px 0;
  border: 0;
  border-top: 1px solid var(--border);
}

.pd-preview-empty {
  padding: 16px 2px;
  color: var(--text-4);
  font-size: 11.5px;
}
</style>
