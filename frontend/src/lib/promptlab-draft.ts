/**
 * 提示词优化（Prompt Lab）的草稿：离开页面再回来，内容与状态都还在。
 *
 * 切换菜单去别的页面会卸载本页组件，所以状态必须落到组件之外——
 * 存 localStorage（`xsv2.promptlab.draft`），除非用户点「清空」否则不删。
 * 草稿只存用户可见的状态（文本、原始文本、载入的提示词、保存表单、视图模式、撤销栈）；
 * 体检结果与可借鉴是按文本现算的，不存。
 */

export interface PromptLabDraft {
  text: string;
  origin: string;
  loaded: { id: string; title: string; category: string; tags: string[]; tag: string } | null;
  loadedBody: string;
  saveForm: { title: string; category: string; tags: string; note: string };
  mode: "origin" | "result" | "diff";
  undoStack: string[];
}

export const PROMPT_LAB_DRAFT_KEY = "xsv2.promptlab.draft";

/** 读草稿；没有、坏了、或文本为空都返回 null。 */
export function loadPromptLabDraft(): PromptLabDraft | null {
  try {
    const raw = localStorage.getItem(PROMPT_LAB_DRAFT_KEY);
    if (!raw) return null;
    const data = JSON.parse(raw) as Partial<PromptLabDraft>;
    if (typeof data.text !== "string" || data.text.trim() === "") return null;
    const loaded = data.loaded;
    return {
      text: data.text,
      origin: typeof data.origin === "string" ? data.origin : data.text,
      loaded:
        loaded && typeof loaded.id === "string"
          ? {
              id: loaded.id,
              title: typeof loaded.title === "string" ? loaded.title : "",
              category: typeof loaded.category === "string" ? loaded.category : "",
              tags: Array.isArray(loaded.tags) ? loaded.tags.filter((tag) => typeof tag === "string") : [],
              tag: typeof loaded.tag === "string" ? loaded.tag : "",
            }
          : null,
      loadedBody: typeof data.loadedBody === "string" ? data.loadedBody : "",
      saveForm: {
        title: typeof data.saveForm?.title === "string" ? data.saveForm.title : "",
        category: typeof data.saveForm?.category === "string" ? data.saveForm.category : "",
        tags: typeof data.saveForm?.tags === "string" ? data.saveForm.tags : "",
        note: typeof data.saveForm?.note === "string" ? data.saveForm.note : "",
      },
      mode: data.mode === "result" || data.mode === "diff" ? data.mode : "origin",
      undoStack: Array.isArray(data.undoStack)
        ? data.undoStack.filter((item): item is string => typeof item === "string")
        : [],
    };
  } catch {
    return null;
  }
}

/** 写草稿。存不下（配额满、隐私模式）时静默跳过。 */
export function savePromptLabDraft(draft: PromptLabDraft): void {
  try {
    localStorage.setItem(PROMPT_LAB_DRAFT_KEY, JSON.stringify(draft));
  } catch {
    /* 存不下只影响下次回来时是否还留着内容。 */
  }
}

/** 清掉草稿（用户点「清空」时）。 */
export function clearPromptLabDraft(): void {
  try {
    localStorage.removeItem(PROMPT_LAB_DRAFT_KEY);
  } catch {
    /* ignore */
  }
}
