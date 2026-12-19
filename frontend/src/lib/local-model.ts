/**
 * 本地模型的选择（Prompt Lab 顶栏与设置页共用一份）。
 *
 * 选择写成 `"providerId::model"` 一个字符串：两个页面各自独立记 id 与 model
 * 会产生「选了 A 的模型但 provider 还是 B」这种对不上的状态，合成一个值就没这问题。
 * 存在 localStorage 里，下次打开还是同一个模型；探测本身不进缓存——每次进来都重探。
 */
import { ref } from "vue";

const STORAGE_KEY = "xsv2.promptlab.model";
const SEPARATOR = "::";

/** 当前选中的 `providerId::model`；空串表示「没选过，用后端第一个」。 */
export const modelChoice = ref("");

/** 把 providerId 与 model 拼成选择值。 */
export function joinModelChoice(providerId: string, model: string): string {
  if (!providerId && !model) return "";
  return `${providerId}${SEPARATOR}${model}`;
}

/** 拆开选择值；空串或无分隔符时返回空字符串（后端会用默认值）。 */
export function splitModelChoice(choice: string): { providerId: string; model: string } {
  const at = choice.indexOf(SEPARATOR);
  if (at < 0) return { providerId: "", model: "" };
  return { providerId: choice.slice(0, at), model: choice.slice(at + SEPARATOR.length) };
}

/** 读回上次的选择；localStorage 不可用时保持空串。 */
export function initModelChoice(): void {
  try {
    modelChoice.value = localStorage.getItem(STORAGE_KEY) || "";
  } catch {
    modelChoice.value = "";
  }
}

/** 改选择并写回 localStorage。 */
export function setModelChoice(next: string): void {
  modelChoice.value = next;
  try {
    localStorage.setItem(STORAGE_KEY, next);
  } catch {
    /* localStorage 不可用时只影响下次启动的记忆。 */
  }
}

/**
 * 从已探测的 provider 列表里挑一个可用的选择值：选过的还在就用它，否则用第一个。
 *
 * models 允许为 null：后端返回的 Go 切片在 TS 里是 `string[] | null`。
 */
export function resolveModelChoice(
  providers: { id: string; models: string[] | null }[],
  choice = modelChoice.value,
): { providerId: string; model: string } {
  const wanted = splitModelChoice(choice);
  if (wanted.providerId && wanted.model) {
    const hit = providers.find(
      (p) => p.id === wanted.providerId && (p.models ?? []).includes(wanted.model),
    );
    if (hit) return wanted;
  }
  for (const provider of providers) {
    const models = provider.models ?? [];
    if (models.length > 0) return { providerId: provider.id, model: models[0] };
  }
  return { providerId: "", model: "" };
}

initModelChoice();
