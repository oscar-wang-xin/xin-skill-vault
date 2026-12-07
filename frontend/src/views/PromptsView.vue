<script setup lang="ts">
/**
 * 提示词页：分类、搜索、编辑与版本记录。
 * 类名沿用 .view / .view-head / .prompt-layout / .pcat-* / .prompt-card / .pd-* / .pv-* 。
 * 桌面端优先读 Go 服务；浏览器预览或服务不可用时保留示例数据。
 */
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";
import { renderMarkdown } from "@/lib/markdown";

import sampleData, { type PromptCategory, type PromptRecord, type PromptVersion } from "@/lib/sample-data";
import { tagOf } from "@/lib/tags";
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
  updatePrompt,
  serviceErrorText,
  openExternalURL,
  type PromptCategoryDTO,
  type PromptDTO,
} from "@/services/vault";

const ui = useUiStore();
const vault = useVault();

type CatNode = PromptCategory & { depth: number };
type SortBy = "updated" | "created" | "name" | "category";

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
  const at = (iso: string) => (iso ? iso.slice(0, 16).replace("T", " ") : "");
  return {
    id: dto.id,
    title: dto.title,
    category: dto.category || "未分类",
    created: at(dto.createdAt),
    body: dto.body,
    tags: [...(dto.tags ?? [])],
    updated: at(dto.updatedAt),
    versions: (dto.versions ?? []).map((v) => ({
      tag: v.tag,
      at: at(v.at),
      title: v.title,
      category: v.category || "未分类",
      tags: [...(v.tags ?? [])],
      body: v.body,
      note: v.note,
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

/** 首屏是否还在读提示词；读之前显示占位，避免先闪「这个分类还没有提示词」。 */
const booting = ref(true);

const refreshPrompts = async () => {
  try {
    const data = await listPrompts();
    if (data === null) return;
    list.value = data.map(toPromptRecord);
    vault.promptsCount = data.length;
    await loadCategories();
  } finally {
    booting.value = false;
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
const sortBy = ref<SortBy>("updated");
const sortDir = ref<"asc" | "desc">("desc");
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
const draft = ref({ title: "", category: "未分类", tags: "", body: "" });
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

const categoryOf = (p: PromptRecord) => p.category || "未分类";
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
  const names = categoryList.value.map((c) => c.name);
  for (const p of list.value) if (!names.includes(categoryOf(p))) names.push(categoryOf(p));
  if (!names.includes("未分类")) names.push("未分类");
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
  const q = query.value.trim().toLowerCase();
  const filtered = list.value.filter((p) => {
    if (category.value !== "all" && categoryOf(p) !== category.value) return false;
    if (!q) return true;
    return (
      p.title.toLowerCase().includes(q) ||
      bodyOf(p).toLowerCase().includes(q) ||
      p.tags.some((t) => t.toLowerCase().includes(q))
    );
  });

  const dir = sortDir.value === "asc" ? 1 : -1;
  return [...filtered].sort((a, b) => {
    let r: number;
    if (sortBy.value === "name") r = a.title.localeCompare(b.title, "zh-CN");
    else if (sortBy.value === "category") r = categoryOf(a).localeCompare(categoryOf(b), "zh-CN");
    else if (sortBy.value === "created") r = String(a.created).localeCompare(String(b.created));
    else r = String(a.versions[0]?.at || "").localeCompare(String(b.versions[0]?.at || ""));
    if (r === 0) r = a.title.localeCompare(b.title, "zh-CN");
    return r * dir;
  });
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
  return (
    v.title !== d.title ||
    (v.category || "未分类") !== (d.category || "未分类") ||
    (v.tags || []).join(",") !== parseTags(d.tags).join(",") ||
    v.body !== d.body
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
  draft.value = { title: "", category: "未分类", tags: "", body: "" };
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
    ui.toast("有未保存修改：再点一次关闭会放弃修改", "warn");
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
    ui.toast("标题和正文不能为空", "warn");
    return null;
  }
  const tags = parseTags(draft.value.tags);
  const cat = draft.value.category || "未分类";
  const at = stamp();

  let p = editId.value ? list.value.find((x) => x.id === editId.value) : null;
  if (!p) {
    p = {
      id: `p${Date.now()}`,
      title,
      category: cat,
      tags,
      updated: "刚刚",
      created: at,
      versions: [],
    };
    list.value.unshift(p);
    editId.value = p.id;
  }

  p.title = title;
  p.category = cat;
  p.tags = tags;
  p.updated = "刚刚";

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
      note: p.versions.length ? "新版本" : "初稿",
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

const saveDraft = async () => {
  const wasNew = !editId.value;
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
          note: "保存修改",
        });
    if (saved) {
      await refreshPrompts();
      editId.value = saved.id;
      ui.toast(`已保存为 ${saved.versions?.[0]?.tag ?? tag}`, "ok");
      return;
    }
  }
  if (vault.backendLoaded) {
    await refreshPrompts();
    ui.toast(`保存失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  ui.toast(`已保存 · ${tag}`, "ok");
};

const saveAsNew = async () => {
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
          note: "新版本",
        });
    if (saved) {
      await refreshPrompts();
      editId.value = saved.id;
      ui.toast(`已保存为新版本 ${saved.versions?.[0]?.tag ?? tag}`, "ok");
      return;
    }
  }
  if (vault.backendLoaded) {
    await refreshPrompts();
    ui.toast(`保存失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  ui.toast(`已保存为新版本 ${tag}`, "ok");
};

const deleteCurrentPrompt = async () => {
  const p = current.value;
  if (!p) return;
  if (!(await confirmAction(`删除提示词「${p.title}」及其全部版本？文件会从提示词目录移除。`, {
    title: "删除提示词",
    confirmText: "删除",
    tone: "danger",
  }))) return;
  const ok = await deletePrompt(p.id);
  if (!ok) {
    ui.toast(`删除失败：${serviceErrorText("后端不可用或提示词不存在")}`, "warn");
    return;
  }
  list.value = list.value.filter((item) => item.id !== p.id);
  open.value = false;
  editId.value = null;
  ui.toast(`已删除提示词：${p.title}`, "ok");
};

const deleteVersion = async () => {
  const p = current.value;
  if (!p || p.versions.length <= 1) {
    ui.toast("至少保留一个版本", "warn");
    return;
  }
  const removed = p.versions[versionIdx.value];
  if (!removed) return;
  const saved = await deletePromptVersion({ promptId: p.id, tag: removed.tag });
  if (saved) {
    const mapped = toPromptRecord(saved);
    list.value = list.value.map((item) => (item.id === mapped.id ? mapped : item));
    draftFromVersion(mapped, 0);
    ui.toast(`已删除版本 ${removed.tag}`, "ok");
    return;
  }
  p.versions.splice(versionIdx.value, 1);
  versionIdx.value = Math.min(versionIdx.value, p.versions.length - 1);
  draftFromVersion(p, versionIdx.value);
  ui.toast(`已删除版本 ${removed.tag}`, "ok");
};

const copyText = (text: string) => {
  if (navigator.clipboard?.writeText) {
    navigator.clipboard.writeText(text).catch(() => {});
    return;
  }
  const ta = document.createElement("textarea");
  ta.value = text;
  document.body.appendChild(ta);
  ta.select();
  try {
    document.execCommand("copy");
  } catch {
    /* 剪贴板不可用时静默跳过 */
  }
  ta.remove();
};

const copyDraft = () => {
  copyText(draft.value.body);
  ui.toast("已复制当前版本正文", "ok");
};

const copyCurrent = (p: PromptRecord) => {
  copyText(bodyOf(p));
  ui.toast(`已复制：${p.title}（${versionTagOf(p)}）`, "ok");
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

  if (kind === "bold") wrap("**", "**", "文本");
  else if (kind === "italic") wrap("*", "*", "文本");
  else if (kind === "code") wrap("`", "`", "code");
  else if (kind === "link") wrap("[", "](url)", "文本");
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
    title: "重命名分类",
    message: `修改「${c.name}」的名称`,
    label: "分类名称",
    value: c.name,
    placeholder: "支持 父级/子级",
    maxLength: 80,
  });
  if (raw === null || raw.trim() === c.name) return;
  const next = raw.trim();
  const data = await renamePromptCategory({ name: c.name, newName: next.trim() });
  if (data === null) {
    ui.toast("重命名失败：目标分类已存在或目录不可写", "warn");
    return;
  }
  categoryList.value = data.map(toCategory);
  if (category.value === c.name) category.value = next.trim();
  ui.toast(`已重命名为「${next.trim()}」`, "ok");
};

const addCategory = async (selectForDraft = false) => {
  const raw = await promptAction({
    title: "新建分类",
    message: "支持用「父级/子级」创建层级分类",
    label: "分类名称",
    placeholder: "例如 写作/长文",
    maxLength: 80,
  });
  if (!raw) return;
  const name = raw.trim();
  const data = await createPromptCategory(name);
  if (data === null) {
    ui.toast("新建分类失败：分类已存在或名称不合法", "warn");
    return;
  }
  categoryList.value = data.map(toCategory);
  if (selectForDraft) draft.value.category = name;
  ui.toast(`已创建分类「${name}」`, "ok");
};

const deleteCategory = async (c: CatNode) => {
  if (!(await confirmAction(`删除空分类「${c.name}」？分类里还有提示词时不会删除。`, {
    title: "删除分类",
    confirmText: "删除",
    tone: "danger",
  }))) return;
  const data = await deletePromptCategory(c.name);
  if (data === null) {
    ui.toast("分类里还有提示词，不能删除", "warn");
    return;
  }
  categoryList.value = data.map(toCategory);
  if (category.value === c.name) category.value = "all";
  ui.toast(`已删除分类「${c.name}」`, "ok");
};

/* ---------- 列宽拖拽 ---------- */
const dragX = (e: PointerEvent, onMove: (ev: PointerEvent) => void) => {
  e.preventDefault();
  const move = (ev: PointerEvent) => onMove(ev);
  const up = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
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
      <div class="prompt-tabs" role="tablist" aria-label="提示词视图">
        <button
          class="prompt-tab"
          :class="{ active: promptTab === 'mine' }"
          type="button"
          role="tab"
          :aria-selected="promptTab === 'mine'"
          @click="promptTab = 'mine'"
        >
          <AppIcon name="file" :size="13" /> 我的
        </button>
        <button
          class="prompt-tab"
          :class="{ active: promptTab === 'tips' }"
          type="button"
          role="tab"
          :aria-selected="promptTab === 'tips'"
          @click="promptTab = 'tips'"
        >
          <AppIcon name="sparkles" :size="13" /> 技巧
        </button>
      </div>
    </div>

    <!-- 技巧页：远程清单，可一键加入「我的」 -->
    <PromptTips v-if="promptTab === 'tips'" :on-added="onTipAdded" />

    <template v-else>
      <ViewHead>
        {{ list.length }} 条 · 按分类整理提示词，版本可回溯与复制
        <template #actions>
          <button
            class="btn primary"
            type="button"
            data-tip="新建一条提示词，首次保存生成 v1"
            @click="openNew"
          >
            <AppIcon name="plus" :size="15" /> 新建提示词
          </button>
        </template>
      </ViewHead>

      <div class="prompt-layout" :style="{ '--prompt-side-w': `${sideW}px` }">
          <aside class="prompt-side">
            <div class="prompt-side-head">
              <span class="prompt-side-label">分类</span>
            </div>

          <ViewSkeleton
            v-if="booting"
            variant="rows"
            :count="4"
            class="pcat-boot"
            label="正在载入分类"
          />

          <div
            v-if="!booting"
            class="pcat-item fixed"
            :class="{ active: category === 'all' }"
            data-tip="显示全部提示词"
            @click="category = 'all'"
          >
            <span class="pcat-name">全部</span>
            <i>{{ list.length }}</i>
          </div>

          <div v-if="!booting" class="pcat-list">
            <div
              v-for="c in categoryTree"
              :key="c.name"
              class="pcat-item"
              :class="{ active: category === c.name }"
              :style="{ paddingLeft: `${8 + c.depth * 14}px` }"
              :data-tip="`保存目录：${c.path}`"
              @click="category = c.name"
            >
              <div class="pcat-main">
                <span class="pcat-name">
                  <span v-if="c.depth" class="pcat-branch">└</span>{{ c.name }}
                </span>
              </div>
              <i>{{ counts[c.name] || 0 }}</i>
              <button
                class="pcat-edit"
                type="button"
                data-tip="编辑分类"
                @click.stop="editCategory(c)"
                aria-label="编辑分类">
                <AppIcon name="settings" :size="12" />
              </button>
              <button
                class="pcat-edit pcat-del"
                type="button"
                data-tip="删除空分类"
                @click.stop="deleteCategory(c)"
                aria-label="删除分类">
                <AppIcon name="trash" :size="12" />
              </button>
            </div>
          </div>

          <button class="pcat-add" type="button" data-tip="新建分类并指定父级与保存目录" @click="addCategory()">
            <AppIcon name="plus" :size="13" /> 添加分类
          </button>
        </aside>

        <div
          class="prompt-resizer"
          data-tip="拖动调整分类列宽度，双击复位"
          @pointerdown="startSideDrag"
          @dblclick="sideW = SIDE_W_DEFAULT"
        ></div>

        <section class="prompt-main">
          <div class="prompt-toolbar">
            <div class="input-wrap prompt-search">
              <AppIcon name="search" :size="14" />
              <input v-model="query" class="input" placeholder="搜索标题、正文或标签…" />
            </div>
            <span class="muted prompt-count">{{ visiblePrompts.length }} 条</span>
            <div class="grow"></div>

            <select v-model="sortBy" class="input prompt-sort" data-tip="排序字段">
              <option value="updated">更新时间</option>
              <option value="created">创建时间</option>
              <option value="name">名称</option>
              <option value="category">分类</option>
            </select>
            <button
              class="btn sort-dir"
              :class="sortDir"
              type="button"
              data-tip="切换正序 / 倒序"
              @click="sortDir = sortDir === 'asc' ? 'desc' : 'asc'"
                aria-label="切换正序 / 倒序">
              <AppIcon name="chevronDown" :size="12" /> {{ sortDir === "asc" ? "正序" : "倒序" }}
            </button>
          </div>

          <div class="prompt-grid prompt-grid-inner">
            <ViewSkeleton
              v-if="booting"
              variant="cards"
              :count="6"
              class="empty-span"
              label="正在载入提示词"
            />
            <div
              v-for="p in visiblePrompts"
              :key="p.id"
              class="prompt-card"
              data-tip="打开编辑"
              @click="openEditor(p)"
            >
              <div class="pc-head">
                <div class="pc-title">{{ p.title }}</div>
                <span class="badge outline">{{ categoryOf(p) }}</span>
              </div>
              <div class="pc-body">{{ bodyOf(p) }}</div>
              <div class="rowflex pc-tags">
                <span
                  v-for="t in p.tags"
                  :key="t"
                  class="tag"
                  :style="{ '--tag-c': tagOf(t).color }"
                  :data-tip="`标签：${t}`"
                >{{ tagOf(t).name }}</span>
              </div>
              <div class="pc-foot">
                <span class="badge outline" :data-tip="`当前版本 · 共 ${p.versions.length} 个`">{{ versionTagOf(p) }}</span>
                <span class="muted pc-time">{{ p.updated }}</span>
                <div class="grow"></div>
                <button class="btn sm" type="button" data-tip="复制当前版本正文" @click.stop="copyCurrent(p)">
                  <AppIcon name="copy" :size="12" /> 复制
                </button>
              </div>
            </div>

            <EmptyState
              v-if="!booting && !visiblePrompts.length"
              class="empty-span"
              icon="sparkles"
              title="这个分类还没有提示词"
              desc="把常用的提示词存进来，下次直接调用。"
            >
              <button class="btn sm empty-action" type="button" data-tip="在这个分类下新建提示词" @click="openNew">
                <AppIcon name="plus" :size="12" /> 新建提示词
              </button>
            </EmptyState>
          </div>
        </section>
        </div>
    </template>

    <Teleport to="body">
      <aside v-if="open" class="prompt-drawer" role="dialog" aria-label="提示词编辑器">
        <div class="pd-head">
          <div class="pd-title">
            <h3>{{ current ? "编辑提示词" : "新建提示词" }}</h3>
            <span class="pd-file" data-tip="每个版本保存为独立 Markdown 文档（.md）">
              <AppIcon name="file" :size="10" /> .md
            </span>
            <span class="pd-dirty" :class="{ on: dirty }">{{ dirty ? "有未保存修改" : "已保存" }}</span>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭编辑器" @click="requestClose" aria-label="关闭编辑器">
            <AppIcon name="x" :size="16" />
          </button>
        </div>

        <div class="pd-body" :style="{ '--prompt-split': `${splitPct}%` }">
          <div class="pd-left">
            <div class="pd-version-bar">
              <span class="badge accent">{{ currentVersions[versionIdx]?.tag || "新" }}</span>
              <span class="muted">
                第 {{ currentVersions.length ? versionIdx + 1 : 0 }} / {{ currentVersions.length }} 个版本
              </span>
              <div class="grow"></div>
              <span class="muted mono pd-stamp">{{ currentVersions[versionIdx]?.at || "" }}</span>
            </div>

            <div class="pd-field">
              <label>标题</label>
              <input v-model="draft.title" class="input" placeholder="给这条提示词起个名字" />
            </div>

            <div class="pd-row">
              <div class="pd-field">
                <label>分类</label>
                <div class="pd-cat-picker">
                  <select v-model="draft.category" class="input">
                    <option v-for="c in categoryNames" :key="c" :value="c">{{ c }}</option>
                  </select>
                  <button
                    class="icon-btn sm"
                    type="button"
                    data-tip="新建分类"
                    aria-label="新建分类"
                    @click="addCategory(true)"
                  >
                    <AppIcon name="plus" :size="14" />
                  </button>
                </div>
              </div>
              <div class="pd-field">
                <label>标签</label>
                <input v-model="draft.tags" class="input" placeholder="用逗号分隔" />
              </div>
            </div>

            <div class="pd-field pd-body-field">
              <div class="pd-content-head">
                <label>内容</label>
                <div class="pd-content-actions">
                  <button class="btn sm ghost" type="button" data-tip="复制当前版本内容" @click="copyDraft">
                    <AppIcon name="copy" :size="12" /> 复制
                  </button>
                  <div class="md-view-switch" role="group" aria-label="编辑与预览">
                    <button type="button" :class="{ active: !bodyPreview }" @click="bodyPreview = false">
                      <AppIcon name="edit" :size="11" />编辑
                    </button>
                    <button type="button" :class="{ active: bodyPreview }" @click="bodyPreview = true">
                      <AppIcon name="eye" :size="11" />预览
                    </button>
                  </div>
                </div>
              </div>
              <div v-if="!bodyPreview" class="md-toolbar">
                <template v-if="!bodyPreview">
                  <button class="md-btn" type="button" data-tip="加粗 **文本**" @click="applyMd('bold')">B</button>
                  <button class="md-btn" type="button" data-tip="斜体 *文本*" @click="applyMd('italic')"><i>I</i></button>
                  <button class="md-btn" type="button" data-tip="二级标题" @click="applyMd('h2')">H2</button>
                  <span class="md-sep"></span>
                  <button class="md-btn" type="button" data-tip="无序列表" @click="applyMd('ul')">• 列表</button>
                  <button class="md-btn" type="button" data-tip="有序列表" @click="applyMd('ol')">1. 列表</button>
                  <button class="md-btn" type="button" data-tip="引用" @click="applyMd('quote')">&gt;</button>
                  <span class="md-sep"></span>
                  <button class="md-btn" type="button" data-tip="行内代码" @click="applyMd('code')">&lt;/&gt;</button>
                  <button class="md-btn" type="button" data-tip="代码块" @click="applyMd('codeblock')">```</button>
                  <button class="md-btn" type="button" data-tip="链接 [文本](url)" @click="applyMd('link')">🔗</button>
                </template>
              </div>
              <textarea
                v-if="!bodyPreview"
                ref="bodyEl"
                v-model="draft.body"
                class="pd-textarea"
                placeholder="支持 Markdown，写下提示词内容…"
              ></textarea>
              <div v-else class="pd-preview" aria-label="Markdown 预览" @click="openPreviewLink">
                <div v-if="draft.body.trim()" class="pd-preview-body" v-html="previewHtml"></div>
                <div v-else class="pd-preview-empty">还没有内容，切回编辑开始写。</div>
              </div>
            </div>

            <div class="pd-foot">
              <button
                v-if="current"
                class="btn danger"
                type="button"
                data-tip="删除整条提示词与全部版本"
                @click="deleteCurrentPrompt"
              >
                <AppIcon name="trash" :size="12" /> 删除提示词
              </button>
              <button
                v-if="current"
                class="btn ghost"
                type="button"
                :disabled="currentVersions.length <= 1"
                :data-tip="currentVersions.length <= 1 ? '至少保留一个版本' : '删除当前版本'"
                @click="deleteVersion"
              >
                <AppIcon name="trash" :size="12" /> 删除当前版本
              </button>
              <div class="grow"></div>
              <button class="btn" type="button" data-tip="覆盖当前选中的版本" @click="saveDraft">保存</button>
              <button class="btn primary" type="button" data-tip="生成新版本，保留历史" @click="saveAsNew">
                <AppIcon name="plus" :size="12" /> 保存为新版本
              </button>
            </div>
          </div>

          <div
            class="pd-splitter"
            data-tip="拖动调整左右宽度，双击复位"
            @pointerdown="startSplitDrag"
            @dblclick="splitPct = 66"
          ></div>

          <div class="pd-right">
            <div class="pd-right-head">版本历史 <span>{{ currentVersions.length }}</span></div>
            <div class="pv-list">
              <button
                v-for="(v, i) in currentVersions"
                :key="`${v.tag}-${v.at}`"
                class="pv-item"
                :class="{ active: i === versionIdx }"
                type="button"
                @click="loadVersion(i)"
              >
                <div class="pv-top">
                  <b>{{ v.tag }}</b>
                  <span>{{ v.title || draft.title || "未命名" }}</span>
                  <em>{{ v.category || "未分类" }}</em>
                </div>
                <div class="pv-snippet">{{ snippetOf(v.body) }}</div>
                <div class="pv-meta">
                  {{ (v.tags || []).map((t) => `#${t}`).join(" ") }}<span>{{ v.at }}</span>
                </div>
              </button>
              <EmptyState v-if="!currentVersions.length" class="empty-tight" desc="保存后生成 v1" />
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
