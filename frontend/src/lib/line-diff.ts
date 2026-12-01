export type DiffKind = "same" | "add" | "remove";

export type DiffRow = {
  kind: DiffKind;
  text: string;
  baseNo?: number;
  targetNo?: number;
};

const MAX_LINES = 1500;

/** 行级 LCS。超大文件退化为整段替换，避免在界面上卡死。 */
export function diffLines(base: string, target: string): DiffRow[] {
  const left = splitLines(base);
  const right = splitLines(target);
  if (left.length > MAX_LINES || right.length > MAX_LINES) {
    return [
      ...left.map((text, index) => ({ kind: "remove" as const, text, baseNo: index + 1 })),
      ...right.map((text, index) => ({ kind: "add" as const, text, targetNo: index + 1 })),
    ];
  }

  const table: number[][] = Array.from({ length: left.length + 1 }, () => new Array(right.length + 1).fill(0));
  for (let i = left.length - 1; i >= 0; i -= 1) {
    for (let j = right.length - 1; j >= 0; j -= 1) {
      table[i][j] = left[i] === right[j] ? table[i + 1][j + 1] + 1 : Math.max(table[i + 1][j], table[i][j + 1]);
    }
  }

  const rows: DiffRow[] = [];
  let i = 0;
  let j = 0;
  while (i < left.length && j < right.length) {
    if (left[i] === right[j]) {
      rows.push({ kind: "same", text: left[i], baseNo: i + 1, targetNo: j + 1 });
      i += 1;
      j += 1;
    } else if (table[i + 1][j] >= table[i][j + 1]) {
      rows.push({ kind: "remove", text: left[i], baseNo: i + 1 });
      i += 1;
    } else {
      rows.push({ kind: "add", text: right[j], targetNo: j + 1 });
      j += 1;
    }
  }
  while (i < left.length) {
    rows.push({ kind: "remove", text: left[i], baseNo: i + 1 });
    i += 1;
  }
  while (j < right.length) {
    rows.push({ kind: "add", text: right[j], targetNo: j + 1 });
    j += 1;
  }
  return rows;
}

export function splitLines(text: string): string[] {
  if (!text) return [];
  return text.replace(/\r\n/g, "\n").replace(/\r/g, "\n").split("\n");
}
