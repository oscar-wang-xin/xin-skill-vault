/**
 * 提示词页的数据层：列表 / 分类的加载、DTO → 视图模型转换，以及派生计数。
 *
 * 列表、编辑器、分类动作都从这里取同一份 list / categoryList，
 * 保证「刷新一次、处处一致」。
 */
import { computed, ref } from "vue";

import { t } from "@/i18n";
import { PROMPT_ROOT } from "@/lib/paths";
import sampleData, { type PromptCategory, type PromptRecord } from "@/lib/sample-data";
import { localTime } from "@/lib/time";
import {
  getAppConfig,
  listPromptCategories,
  listPrompts,
  type PromptCategoryDTO,
  type PromptDTO,
} from "@/services/vault";
import { useVault } from "@/stores/vault";

/** 内置分类的规范值；界面显示时按语言翻译，存储始终用它。 */
import { UNCATEGORIZED } from "@/lib/categories";

export { UNCATEGORIZED };

export type CatNode = PromptCategory & { depth: number };

/** 编辑器里的草稿；字段与表单一一对应。 */
export interface PromptDraft {
  title: string;
  category: string;
  tags: string;
  body: string;
}

/** 标签输入按逗号 / 空白拆分；存储与比较都用这个结果。 */
export const parseTags = (raw: string) =>
  String(raw || "")
    .split(/[,，\s]+/)
    .map((tag) => tag.trim())
    .filter(Boolean);

export function usePromptData() {
  const vault = useVault();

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
      score: dto.score,
      level: dto.level,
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

  return {
    promptRoot,
    categoryList,
    list,
    booting,
    toPromptRecord,
    toCategory,
    loadCategories,
    refreshPrompts,
    onTipAdded,
    loadPromptRoot,
    categoryLabel,
    categoryOf,
    bodyOf,
    versionTagOf,
    snippetOf,
    categoryTree,
    categoryNames,
    counts,
  };
}
