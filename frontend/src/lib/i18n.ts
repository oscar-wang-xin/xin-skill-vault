import { ref } from "vue";

import en from "./i18n-en.json";

export type Locale = "zh" | "en";

const STORAGE_KEY = "xsv2-locale";
const CJK = /[\u4e00-\u9fff]/;
const SKIP = [
  "script",
  "style",
  "pre",
  "code",
  "textarea",
  "[contenteditable='true']",
  "[data-i18n-skip]",
].join(",");

const dictionary: Record<string, string> = {
  ...(en as Record<string, string>),
  "简体中文": "Simplified Chinese",
  "已保存 · 语言": "Saved · Language",
  "界面语言": "Interface language",
  "界面支持简体中文和英文，切换后立即生效": "The interface supports Simplified Chinese and English; changes apply immediately",
  "一份技能，": "One skill, ",
  "所有 Agent 共用。": "shared by every Agent.",
  "分发技能": "Distribute skills",
  "链接优先": "Prefer links",
  "复制部署": "Copy mode",
  "智能匹配": "Auto",
  "本地仓库": "Local vault",
};

/** 计数器里的单位通常是独立文本节点，补上无法被整句词典覆盖的片段。 */
const fragmentRules: Array<[RegExp, string]> = [
  [/已选/g, "Selected"],
  [/(\d+)\s*个技能/g, "$1 skills"],
  [/(\d+)\s*个组合/g, "$1 groups"],
  [/(\d+)\s*个结果/g, "$1 results"],
  [/(\d+)\s*个源/g, "$1 sources"],
  [/(\d+)\s*个 Agent/g, "$1 Agents"],
  [/(\d+)\s*项/g, "$1 items"],
  [/(\d+)\s*分钟前/g, "$1 min ago"],
  [/(\d+)\s*小时前/g, "$1 hours ago"],
  [/(\d+)\s*天前/g, "$1 days ago"],
  [/(\d+)\s*分钟/g, "$1 minutes"],
  [/(\d+)\s*小时/g, "$1 hours"],
];

const textOriginals = new WeakMap<Text, string>();
const attrOriginals = new WeakMap<Element, Record<string, string>>();
const translatedAttrs = ["title", "placeholder", "aria-label", "data-tip", "alt"];

let observer: MutationObserver | null = null;

export const locale = ref<Locale>("zh");

const translateValue = (value: string): string => {
  const key = value.trim();
  if (!key || !CJK.test(key)) return value;

  let translated = dictionary[key];
  if (!translated) {
    translated = key;
    for (const [pattern, replacement] of fragmentRules) {
      translated = translated.replace(pattern, replacement);
    }
    if (translated === key) return value;
  }

  const start = value.indexOf(key);
  return value.slice(0, start) + translated + value.slice(start + key.length);
};

const insideSkipped = (node: Node | null): boolean => {
  const element = node instanceof Element ? node : node?.parentElement;
  return !!element?.closest(SKIP);
};

const translateTextNode = (node: Text) => {
  if (insideSkipped(node) || !CJK.test(node.data)) return;
  textOriginals.set(node, node.data);
  const next = translateValue(node.data);
  if (next !== node.data) node.data = next;
};

const translateAttr = (element: Element, name: string) => {
  if (insideSkipped(element)) return;
  const value = element.getAttribute(name);
  if (!value || !CJK.test(value)) return;
  const stored = attrOriginals.get(element) ?? {};
  if (!(name in stored)) stored[name] = value;
  attrOriginals.set(element, stored);
  const next = translateValue(value);
  if (next !== value) element.setAttribute(name, next);
};

const translateTree = (root: Node) => {
  if (root instanceof Text) {
    translateTextNode(root);
    return;
  }
  if (root instanceof Element) {
    if (insideSkipped(root)) return;
    for (const name of translatedAttrs) translateAttr(root, name);
  }
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
  let current = walker.nextNode();
  while (current) {
    if (current instanceof Text) translateTextNode(current);
    else if (current instanceof Element) {
      for (const name of translatedAttrs) translateAttr(current, name);
    }
    current = walker.nextNode();
  }
};

const restoreTree = (root: Node) => {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
  let current: Node | null = root;
  while (current) {
    if (current instanceof Text) {
      const original = textOriginals.get(current);
      if (original !== undefined) current.data = original;
    } else if (current instanceof Element) {
      const originals = attrOriginals.get(current);
      if (originals) {
        for (const [name, value] of Object.entries(originals)) current.setAttribute(name, value);
      }
    }
    current = walker.nextNode();
  }
};

const startObserver = () => {
  if (observer) return;
  observer = new MutationObserver((records) => {
    for (const record of records) {
      if (record.type === "characterData" && record.target instanceof Text) {
        translateTextNode(record.target);
      } else if (record.type === "childList") {
        for (const node of Array.from(record.addedNodes)) translateTree(node);
      } else if (record.type === "attributes" && record.target instanceof Element && record.attributeName) {
        translateAttr(record.target, record.attributeName);
      }
    }
  });
  observer.observe(document.documentElement, {
    childList: true,
    characterData: true,
    subtree: true,
    attributes: true,
    attributeFilter: translatedAttrs,
  });
};

const stopObserver = () => {
  observer?.disconnect();
  observer = null;
};

export function setLocale(next: string): Locale {
  const normalized: Locale = next === "en" ? "en" : "zh";
  locale.value = normalized;
  document.documentElement.lang = normalized === "en" ? "en" : "zh-CN";
  try {
    localStorage.setItem(STORAGE_KEY, normalized);
  } catch {
    /* localStorage 不可用时只影响下次启动的预加载。 */
  }

  if (normalized === "en") {
    startObserver();
    if (document.body) translateTree(document.body);
  } else {
    stopObserver();
    if (document.body) restoreTree(document.body);
  }
  return normalized;
}

export function initLocale(): void {
  let stored = "zh";
  try {
    stored = localStorage.getItem(STORAGE_KEY) || "zh";
  } catch {
    /* 使用默认中文。 */
  }
  setLocale(stored);
}
