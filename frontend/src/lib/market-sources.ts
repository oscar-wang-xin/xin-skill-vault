/**
 * 市场源：桌面端以后端 config.json 为准，浏览器预览退回 localStorage。
 * 设置页与市场页共用这一份，避免两处各存一套。
 */
import { ref } from "vue";

import { t } from "@/i18n";
import type { MarketSource } from "@/lib/types";
import { getMarketSources, saveMarketSources as saveToBackend } from "@/services/vault";

const STORAGE_KEY = "xsv2-market-sources";
/** 旧演示源：不是真实可匿名访问的索引，读取时丢弃。 */
const DEMO_URLS = new Set([
  "https://skills.sh/index.json",
  "https://skillsmp.com/api/index.json",
  "https://skillhub.dev/index.json",
  "https://clawhub.ai/",
  "https://skillsmp.com/",
  "https://www.skillhub.cn/",
]);

const normalize = (sources: MarketSource[]): MarketSource[] =>
  sources.map((source, index) => ({ ...source, priority: index + 1 }));

const readLocal = (): MarketSource[] => {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as MarketSource[];
    if (!Array.isArray(parsed)) return [];
    return normalize(parsed.filter((source) => !DEMO_URLS.has(source.url)));
  } catch {
    return [];
  }
};

const writeLocal = (sources: MarketSource[]) => {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(sources));
  } catch {
    /* 浏览器预览的存储不可用不影响当前会话 */
  }
};

export const BUILTIN_MARKET_URL = "https://www.skills.sh/";

const DEFAULT_SOURCE: MarketSource = {
  id: "skills-sh",
  name: "skills.sh",
  url: BUILTIN_MARKET_URL,
  kind: "skills.sh",
  enabled: true,
  priority: 1,
  lastSync: t("market.not_yet_synchronized"),
};

export const isBuiltinMarketSource = (source: MarketSource): boolean =>
  source.url === BUILTIN_MARKET_URL;

const withBuiltinMarketSource = (sources: MarketSource[]): MarketSource[] => {
  const next = [...sources];
  if (!next.some((source) => source.url === BUILTIN_MARKET_URL)) {
    next.unshift({ ...DEFAULT_SOURCE });
  }
  return normalize(next);
};

const localSources = readLocal();
export const marketSources = ref<MarketSource[]>(withBuiltinMarketSource(localSources));

/** 从后端加载；旧 localStorage 里有真实源时迁移一次。 */
export async function loadMarketSources(): Promise<void> {
  const remote = await getMarketSources();
  if (remote === null) return;
  if (remote.length === 0) {
    marketSources.value = withBuiltinMarketSource(marketSources.value);
    await persistMarketSources(marketSources.value);
    return;
  }
  marketSources.value = withBuiltinMarketSource(remote.map((source) => ({
    ...source,
    kind: source.kind === "skills.sh" ? "skills.sh" : "json",
    lastSync: source.lastSync || t("market.not_yet_synchronized"),
  })));
}

/** 保存到后端；浏览器预览只写 localStorage。返回是否成功。 */
export async function persistMarketSources(sources: MarketSource[]): Promise<boolean> {
  marketSources.value = withBuiltinMarketSource(sources);
  writeLocal(marketSources.value);
  const saved = await saveToBackend(marketSources.value);
  if (saved) {
    marketSources.value = withBuiltinMarketSource(saved.map((source) => ({
      ...source,
      kind: source.kind === "skills.sh" ? "skills.sh" : "json",
      lastSync: source.lastSync || t("market.not_yet_synchronized"),
    })));
    writeLocal(marketSources.value);
    return true;
  }
  return false;
}
