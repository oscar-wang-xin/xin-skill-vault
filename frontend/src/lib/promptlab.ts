/**
 * 提示词优化的纯函数工具：行级 diff 与「UTF-8 字节偏移 → JS 下标」换算。
 *
 * diff 复用 `lib/line-diff`（仓库里已有的 LCS 实现），这里只做一步合并：
 * 同一段连续的「删 + 增」成对合并成「修改」，界面上用黄色标出来。
 */
import { diffLines } from "./line-diff";

export type PromptDiffKind = "same" | "add" | "remove" | "modify";

export interface PromptDiffRow {
  kind: PromptDiffKind;
  /** 原行；`add` 时为空。 */
  text: string;
  /** 新行；`remove` 与 `same` 时为空。 */
  next: string;
}

export interface PromptDiffSummary {
  added: number;
  removed: number;
  changed: number;
}

/** 行级 diff：绿=新增、红=删除、黄=修改、无色=未变。 */
export function promptDiff(base: string, target: string): PromptDiffRow[] {
  const rows = diffLines(base, target);
  const out: PromptDiffRow[] = [];
  let i = 0;
  while (i < rows.length) {
    const row = rows[i];
    if (row.kind === "same") {
      out.push({ kind: "same", text: row.text, next: row.text });
      i += 1;
      continue;
    }
    const removes: string[] = [];
    const adds: string[] = [];
    while (i < rows.length && rows[i].kind === "remove") {
      removes.push(rows[i].text);
      i += 1;
    }
    while (i < rows.length && rows[i].kind === "add") {
      adds.push(rows[i].text);
      i += 1;
    }
    const pairs = Math.min(removes.length, adds.length);
    for (let k = 0; k < pairs; k += 1) {
      out.push({ kind: "modify", text: removes[k], next: adds[k] });
    }
    for (let k = pairs; k < removes.length; k += 1) {
      out.push({ kind: "remove", text: removes[k], next: "" });
    }
    for (let k = pairs; k < adds.length; k += 1) {
      out.push({ kind: "add", text: "", next: adds[k] });
    }
  }
  return out;
}

export function promptDiffSummary(rows: PromptDiffRow[]): PromptDiffSummary {
  const summary: PromptDiffSummary = { added: 0, removed: 0, changed: 0 };
  for (const row of rows) {
    if (row.kind === "add") summary.added += 1;
    else if (row.kind === "remove") summary.removed += 1;
    else if (row.kind === "modify") summary.changed += 1;
  }
  return summary;
}

/**
 * 把 Go 侧的 UTF-8 字节偏移换算成 JS 字符串下标。
 *
 * 后端的 SpanStart/SpanEnd 是字节偏移，textarea 的 setSelectionRange 用的是
 * UTF-16 码元下标——中文一个字 3 字节 1 码元，直接套会选错位置。
 */
export function byteToCharIndex(text: string, byteOffset: number): number {
  if (byteOffset <= 0) return 0;
  let bytes = 0;
  let index = 0;
  while (index < text.length && bytes < byteOffset) {
    const code = text.codePointAt(index) ?? 0;
    const units = code > 0xffff ? 2 : 1;
    const size = code < 0x80 ? 1 : code < 0x800 ? 2 : code < 0x10000 ? 3 : 4;
    if (bytes + size > byteOffset) break;
    bytes += size;
    index += units;
  }
  return index;
}

/** 判断后端给的 span 能不能用（-1 表示没位置）。 */
export function usableSpan(start: number, end: number, text: string): boolean {
  if (!Number.isFinite(start) || !Number.isFinite(end)) return false;
  if (start < 0 || end <= start) return false;
  return end <= new TextEncoder().encode(text).length;
}
