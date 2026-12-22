/**
 * 提示词页的编辑器：草稿状态、保存 / 新建版本、版本历史（置顶 / 删除）、
 * Markdown 工具栏、复制与「交给提示词优化」的交接。
 */
import { computed, ref } from "vue";
import { useRouter } from "vue-router";

import { t } from "@/i18n";
import { confirmAction } from "@/lib/confirm";
import { openExternalWithToast } from "@/lib/external-link";
import { renderMarkdown } from "@/lib/markdown";
import { handOffToPromptLab } from "@/lib/promptlab-handoff";
import type { PromptRecord, PromptVersion } from "@/lib/sample-data";
import { usePromptCopy } from "@/composables/usePromptCopy";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import {
  createPrompt,
  deletePrompt,
  deletePromptVersion,
  pinPrompt,
  pinPromptVersion,
  serviceErrorText,
  updatePrompt,
} from "@/services/vault";
import { parseTags, UNCATEGORIZED, type PromptDraft, type usePromptData } from "./usePromptData";

type PromptData = ReturnType<typeof usePromptData>;

export function usePromptEditor(data: PromptData) {
  const ui = useUiStore();
  const vault = useVault();
  const router = useRouter();
  const { list, refreshPrompts, toPromptRecord, categoryOf, bodyOf, versionTagOf } = data;

  const open = ref(false);
  const editId = ref<string | null>(null);
  const versionIdx = ref(0);
  const closeArmed = ref(false);
  const draft = ref<PromptDraft>({ title: "", category: UNCATEGORIZED, tags: "", body: "" });
  const bodyPreview = ref(false);
  const previewHtml = computed(() => renderMarkdown(draft.value.body));
  const openPreviewLink = async (event: MouseEvent) => {
    const anchor = (event.target as Element | null)?.closest?.("a");
    if (!anchor) return;
    const href = anchor.getAttribute("href") || "";
    event.preventDefault();
    if (/^https?:\/\//i.test(href)) {
      // 提示词正文里的链接同样是第三方内容：非 https 会被拦，拦下时把地址显示出来。
      await openExternalWithToast(href, (text, tone) => ui.toast(text, tone ?? "warn"));
    }
  };
  const bodyEl = ref<HTMLTextAreaElement | null>(null);

  /* ---------- 工具 ---------- */
  const pad = (n: number) => String(n).padStart(2, "0");
  const stamp = () => {
    const d = new Date();
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
  };

  /* ---------- 当前记录 ---------- */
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
  const { copyBody } = usePromptCopy();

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

  /**
   * 把当前编辑中的正文交给「提示词优化」页体检。
   *
   * 正文走内存交接（见 lib/promptlab-handoff），路由只留 `?prompt=<id>` 做深链；
   * 带 id 进去之后保存会走「另存为新版本」，原版本不动。
   */
  const sendToPromptLab = () => {
    if (!draft.value.body.trim()) {
      ui.toast(t("prompts.lab_needs_body"), "warn");
      return;
    }
    handOffToPromptLab({
      promptId: editId.value || "",
      // 右栏选中的是哪一版就带上哪一版的 tag：PromptLab 的「保存」按它覆盖，不会盖到别的版本。
      tag: currentVersions.value[versionIdx.value]?.tag || "",
      title: draft.value.title.trim(),
      body: draft.value.body,
      category: draft.value.category || UNCATEGORIZED,
      tags: parseTags(draft.value.tags),
    });
    // 带 id 时把 `?prompt=<id>` 写进路由，刷新或分享后还能按 id 从库里回查。
    void router.push(
      editId.value ? { path: "/prompt-lab", query: { prompt: editId.value } } : "/prompt-lab",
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

  return {
    open,
    editId,
    versionIdx,
    closeArmed,
    draft,
    bodyPreview,
    previewHtml,
    openPreviewLink,
    bodyEl,
    current,
    currentVersions,
    dirty,
    draftFromVersion,
    openEditor,
    openNew,
    loadVersion,
    requestClose,
    saveBusy,
    saveDraft,
    saveAsNew,
    pinVersion,
    pinCard,
    deleteCurrentPrompt,
    deleteVersion,
    copyDraft,
    copyCurrent,
    sendToPromptLab,
    applyMd,
  };
}
