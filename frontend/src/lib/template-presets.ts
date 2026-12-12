/**
 * 提示词变量的取值预设。
 *
 * 按「变量名 → 值」存一份全局预设，而不是绑定到某个提示词：
 * 「项目名」「读者」这类变量在很多提示词里都会出现，存一次就能到处套用。
 * 套用时只填变量名对得上的字段，其余保持用户输入。
 */
export interface TemplatePreset {
  id: string;
  /** 显示名，由值拼成，不单独维护。 */
  label: string;
  values: Record<string, string>;
  createdAt: string;
}

const STORAGE_KEY = "xsv2-template-presets-v1";
const MAX_PRESETS = 20;
const LABEL_LIMIT = 24;

function read(): TemplatePreset[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter((item): item is TemplatePreset => {
      const preset = item as TemplatePreset | null;
      return (
        !!preset &&
        typeof preset.id === "string" &&
        typeof preset.label === "string" &&
        !!preset.values &&
        typeof preset.values === "object"
      );
    });
  } catch {
    return [];
  }
}

function write(presets: TemplatePreset[]): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(presets));
  } catch {
    // 写不进去（隐私模式 / 配额）就算了，预设不是关键数据。
  }
}

/** 从取值里挑出显示名：前两个非空值，太长就截断。 */
export function presetLabel(values: Record<string, string>): string {
  const parts = Object.values(values)
    .map((value) => String(value || "").trim())
    .filter(Boolean)
    .slice(0, 2);
  const text = parts.join(" · ");
  return text.length > LABEL_LIMIT ? `${text.slice(0, LABEL_LIMIT - 1)}…` : text;
}

export function loadTemplatePresets(): TemplatePreset[] {
  return read().sort((a, b) => b.createdAt.localeCompare(a.createdAt));
}

/**
 * 保存一组取值。全空返回 null；与已有预设完全相同的取值直接返回那条，不新增。
 */
export function saveTemplatePreset(values: Record<string, string>): TemplatePreset | null {
  const cleaned: Record<string, string> = {};
  for (const [name, value] of Object.entries(values)) {
    const text = String(value ?? "").trim();
    if (text) cleaned[name] = text;
  }
  if (!Object.keys(cleaned).length) return null;

  const presets = loadTemplatePresets();
  const signature = JSON.stringify(cleaned);
  const existing = presets.find((preset) => JSON.stringify(preset.values) === signature);
  if (existing) return existing;

  const preset: TemplatePreset = {
    id: `tp_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`,
    label: presetLabel(cleaned),
    values: cleaned,
    createdAt: new Date().toISOString(),
  };
  write([preset, ...presets].slice(0, MAX_PRESETS));
  return preset;
}

export function removeTemplatePreset(id: string): void {
  write(loadTemplatePresets().filter((preset) => preset.id !== id));
}

/**
 * 找出能用在当前变量集合上的预设：变量名有交集才算，交集多的排前面。
 */
export function matchTemplatePresets(
  vars: readonly string[],
  presets: readonly TemplatePreset[] = loadTemplatePresets(),
): TemplatePreset[] {
  const wanted = new Set(vars);
  return presets
    .map((preset) => ({
      preset,
      hits: Object.keys(preset.values).filter((name) => wanted.has(name)).length,
    }))
    .filter((item) => item.hits > 0)
    .sort((a, b) => b.hits - a.hits)
    .map((item) => item.preset);
}

/** 把预设里对得上的字段填进给定取值，返回新对象。 */
export function applyTemplatePreset(
  vars: readonly string[],
  values: Record<string, string>,
  preset: TemplatePreset,
): Record<string, string> {
  const next = { ...values };
  for (const name of vars) {
    const value = preset.values[name];
    if (typeof value === "string" && value.trim()) next[name] = value;
  }
  return next;
}
