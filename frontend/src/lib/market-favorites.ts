const FAVORITES_KEY = "xsv2-market-favorites-v1";

/**
 * 市场收藏以条目 ID 集合保存。
 *
 * 市场条目来自远端清单，尚未入技能库，因此不能复用库内 `skill_favorites` 表：
 * 这里按 ID 存一份本地集合，市场列表与卡片据此点亮星标。
 */
let cache: Set<string> | null = null;

const load = (): Set<string> => {
  if (cache) return cache;
  try {
    const raw = localStorage.getItem(FAVORITES_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : [];
    cache = new Set(Array.isArray(parsed) ? parsed.filter((id): id is string => typeof id === "string") : []);
  } catch {
    cache = new Set();
  }
  return cache;
};

const persist = (ids: Set<string>) => {
  cache = ids;
  try {
    localStorage.setItem(FAVORITES_KEY, JSON.stringify([...ids]));
  } catch {
    /* 本地存储不可用时仅保留内存态 */
  }
};

export const marketFavoriteIds = (): string[] => [...load()];

export const isMarketFavorite = (id: string): boolean => load().has(id);

export const setMarketFavorite = (id: string, favorite: boolean): void => {
  const ids = new Set(load());
  if (favorite) ids.add(id);
  else ids.delete(id);
  persist(ids);
};

export const toggleMarketFavorite = (id: string): boolean => {
  const next = !isMarketFavorite(id);
  setMarketFavorite(id, next);
  return next;
};

/**
 * 市场条目的备注同样按 ID 存在本地。
 *
 * 条目还没入技能库，没有 skills 行可以挂 skill_notes；
 * 装进库之后备注不跟着走，这里只是市场侧的使用者笔记。
 */
const NOTES_KEY = "xsv2-market-notes-v1";

let noteCache: Map<string, string> | null = null;

const loadNotes = (): Map<string, string> => {
  if (noteCache) return noteCache;
  try {
    const raw = localStorage.getItem(NOTES_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : {};
    const map = new Map<string, string>();
    if (parsed && typeof parsed === "object") {
      for (const [id, text] of Object.entries(parsed as Record<string, unknown>)) {
        if (typeof text === "string") map.set(id, text);
      }
    }
    noteCache = map;
  } catch {
    noteCache = new Map();
  }
  return noteCache;
};

export const marketNote = (id: string): string => loadNotes().get(id) ?? "";

/** 保存备注；传空串等同于清除，不会留下空条目。 */
export const setMarketNote = (id: string, text: string): void => {
  const map = new Map(loadNotes());
  const trimmed = text.trim();
  if (trimmed) map.set(id, trimmed);
  else map.delete(id);
  noteCache = map;
  try {
    localStorage.setItem(NOTES_KEY, JSON.stringify(Object.fromEntries(map)));
  } catch {
    /* 本地存储不可用时仅保留内存态 */
  }
};
