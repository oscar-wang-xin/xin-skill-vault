import fs from "node:fs";
import path from "node:path";

import { describe, expect, it } from "vitest";

const root = path.resolve(__dirname, "..");

const walk = (dir: string, out: string[] = []): string[] => {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(full, out);
    else if (entry.name.endsWith(".vue")) out.push(full);
  }
  return out;
};

const rel = (file: string) => path.relative(root, file).replace(/\\/g, "/");

/**
 * `defineProps` / `defineEmits` 是宏，但编译后仍是 setup 里的普通声明。
 * 在它们之前读取 props / emit（例如 useFocusTrap(computed(() => props.open), el)）
 * 打包后会抛 "Cannot access ... before initialization"，而类型检查发现不了。
 */
describe("script setup order", () => {
  const files = walk(path.join(root, "src"));

  it("declares props before reading them", () => {
    const offenders: string[] = [];
    for (const file of files) {
      const source = fs.readFileSync(file, "utf8");
      const at = source.indexOf("defineProps");
      if (at < 0) continue;
      const head = source.slice(0, at);
      if (/\bprops\s*[.[]/.test(head) || /\(\s*props\s*[,)]/.test(head)) offenders.push(rel(file));
    }
    expect(offenders).toEqual([]);
  });

  it("declares emits before emitting", () => {
    const offenders: string[] = [];
    for (const file of files) {
      const source = fs.readFileSync(file, "utf8");
      const at = source.indexOf("defineEmits");
      if (at < 0) continue;
      const head = source.slice(0, at);
      if (/\bemit\(/.test(head)) offenders.push(rel(file));
    }
    expect(offenders).toEqual([]);
  });
});
