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
  "外观": "Appearance",
  "主题预设": "Theme presets",
  "机甲冷灰": "Graphite",
  "商务蓝": "Business Blue",
  "薄荷绿": "Mint",
  "阿里橙": "Alibaba Orange",
  "葡萄紫": "Grape Purple",
  "机甲橙黄": "Mecha Orange",
  "中国红": "China Red",
  "水墨黑": "Ink Black",
  "青花瓷": "Porcelain",
  "总览（G O）": "Overview (G O)",
  "技能库（G L）": "Skill Vault (G L)",
  "市场（G M）": "Market (G M)",
  "项目（G J）": "Projects (G J)",
  "提示词（G P）": "Prompts (G P)",
  "设置（G S）": "Settings (G S)",
  "回收站（G T）": "Trash (G T)",
  "Agent（G D）": "Agent (G D)",
  "通用设置": "General settings",
  "外观设置": "Appearance settings",
  "市场源设置": "Market source settings",
  "分发策略设置": "Distribution settings",
  "Agent设置": "Agent settings",
  "数据与备份设置": "Data and backup settings",
  "关于设置": "About settings",
  "已经最新版": "Already up to date",
  "已经最新版，或该技能没有启用的市场源": "Already up to date, or this skill has no enabled market source",
  "切换到「机甲冷灰」主题": 'Switch to "Graphite" theme',
  "切换到「商务蓝」主题": 'Switch to "Business Blue" theme',
  "切换到「薄荷绿」主题": 'Switch to "Mint" theme',
  "切换到「阿里橙」主题": 'Switch to "Alibaba Orange" theme',
  "切换到「葡萄紫」主题": 'Switch to "Grape Purple" theme',
  "切换到「机甲橙黄」主题": 'Switch to "Mecha Orange" theme',
  "切换到「中国红」主题": 'Switch to "China Red" theme',
  "切换到「水墨黑」主题": 'Switch to "Ink Black" theme',
  "切换到「青花瓷」主题": 'Switch to "Porcelain" theme',
};

/** 计数器里的单位通常是独立文本节点，补上无法被整句词典覆盖的片段。 */
const fragmentRules: Array<[RegExp, string]> = [
  [/^切换到「(.+)」主题$/u, 'Switch to "$1" theme'],
  [/^查看技能详情：(.+)$/u, "View skill: $1"],
  [/^更新 (.+)$/u, "Update $1"],
  [/已选/g, "Selected"],
  [/(\d+)\s*个技能/g, "$1 skills"],
  [/(\d+)\s*条技巧/g, "$1 tips"],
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
  [/^(\d+)\s*个项目 · /u, "$1 projects · "],
  [/^(\d+)\s*条 · /u, "$1 prompts · "],
  [/^共 (\d+)\s*项 · /u, "$1 items · "],
  [/左侧选择 Agent，右侧管理它目录里的技能/g, "Select an Agent on the left to manage the skills in its directory on the right"],
  [/当前 v([\d.]+) 的更新内容/u, "What's new in v$1"],
  [/来自 全部来源 的技能 · /g, "Skills from All sources · "],
  [/市场源不可用：/g, "Market source unavailable: "],
  [/；保留当前列表/g, "; keeping the current list"],
  [/已从 (.+) 删除 (\d+) 个条目，技能库源目录未受影响/g, "Deleted $2 items from $1; the vault source directory was not touched"],
  [/已删除 (\d+) 个，失败 (\d+) 个：/g, "Deleted $1, failed $2: "],
  [/没有删除任何条目/g, "No items were deleted"],
  [/^正在导入 /u, "Importing "],
  [/^正在删除 /u, "Deleting "],
  [/^正在更新 /u, "Updating "],
  [/^正在还原 /u, "Restoring "],
  [/^正在同步 /u, "Syncing "],
  [/^正在处理 /u, "Processing "],
  [/^已清除 (\d+) 个日志，(\d+) 个失败$/u, "Cleared $1 logs, $2 failed"],
  [/^已清除 (\d+) 个日志$/u, "Cleared $1 logs"],
  [/^不会自动删除 · 当前 /u, "Never deleted automatically · Current "],
  [/每个项目单独挑选技能，并指定它给哪些 Agent 使用/g, "Each project individually selects skills and specifies which Agents it uses"],
  [/按分类整理提示词，版本可回溯与复制/g, "Organized by category; versions can be traced and copied"],
  [/^创建于 /u, "Created "],
  [/^(\d+) 条$/u, "$1 prompts"],
  [/^共 (\d+) items · /u, "$1 items · "],
  [/^(\d+) Agents 接收$/u, "$1 Agents receiving"],
  [/^流程预览：把 (.+) 以「(.+)」方式交给 (.+)$/u, "Flow preview: hand $1 to $3 via \"$2\""],
  [/^流程预览：(.+) 收到 (.+)，随后校验内容指纹$/u, "Flow preview: $1 received $2, then verifies the content fingerprint"],
  [/^流程预览：/u, "Flow preview: "],
  [/链接/g, "Link"],
  [/复制/g, "Copy"],
  [/^刚刚$/u, "Just now"],
  [/^今天$/u, "Today"],
  [/^昨天$/u, "Yesterday"],
  [/^前天$/u, "Two days ago"],
  [/^(\d+)\s*周前$/u, "$1 weeks ago"],
  [/^(\d+)\s*个月前$/u, "$1 months ago"],
  [/^发现新版本 v(.+)$/u, "New version v$1"],
  [/^当前 v(.+) · 点击查看更新内容$/u, "Current v$1 · Click to view release notes"],
  [/^新版本 v(.+)$/u, "New version v$1"],
  [/^收藏 (.+)$/u, "Favorite $1"],
  [/^取消收藏 (.+)$/u, "Remove $1 from favorites"],
  [/^只看全部的技能（(\d+) 个）$/u, "View only all skills ($1)"],
  [/^只看已收藏的技能（(\d+) 个）$/u, "View only favorited skills ($1)"],
  [/^只显示已收藏的技能 · (\d+)$/u, "Showing favorited skills only · $1"],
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

export function translateText(value: string): string {
  return locale.value === "en" ? translateValue(value) : value;
}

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
