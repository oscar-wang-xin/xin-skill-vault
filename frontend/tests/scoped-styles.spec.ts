import fs from "node:fs";
import path from "node:path";

import { describe, expect, it } from "vitest";

const root = path.resolve(__dirname, "..");
const read = (rel: string) => fs.readFileSync(path.join(root, rel), "utf8");

const walk = (dir: string, out: string[] = []): string[] => {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(full, out);
    else if (entry.name.endsWith(".vue")) out.push(full);
  }
  return out;
};

const rel = (file: string) => path.relative(root, file).replace(/\\/g, "/");

/** 取第一个 `<style scoped>` 块（组件里通常只有一个）。 */
const scopedBlock = (source: string) => {
  const at = source.indexOf("<style scoped>");
  return at < 0 ? "" : source.slice(at);
};

const template = (source: string) => {
  const at = source.indexOf("<style");
  return at < 0 ? source : source.slice(0, at);
};

describe("scoped styles", () => {
  it("keeps the favorite star styling global so child components get it", () => {
    const base = read("src/styles/base.css");
    expect(base).toContain(".favorite-btn.on");
    // 星标渲染在 SkillRow / SkillCard 内部，父视图的 scoped 选择器进不去。
    expect(scopedBlock(read("src/views/LibraryView.vue"))).not.toContain(".favorite-btn");
  });

  it("does not leave child-component classes in a view's scoped block", () => {
    // 组件内部的类名要跟着组件走（base.css 或组件自身），否则在别的页面又用一次就掉样式。
    const views = ["src/views/LibraryView.vue", "src/views/AgentsView.vue"];
    const childClasses = [".r-name", ".r-desc", ".r-folder", ".r-skillname", ".lg-card", ".ag-card"];
    for (const view of views) {
      const scoped = scopedBlock(read(view));
      for (const cls of childClasses) expect(scoped).not.toContain(`${cls} {`);
    }
  });

  it("has a global definition for every scoped style that only another component renders", () => {
    // 父组件的 scoped 选择器只命中子组件根节点，写在里面等于失效。
    // 这类类名必须在 base.css 里有全局定义。
    const files = walk(path.join(root, "src"));
    const sources = new Map(files.map((file) => [file, fs.readFileSync(file, "utf8")]));
    const base = read("src/styles/base.css");
    const inBase = (name: string) => new RegExp(`\\.${name}(?![\\w-])`).test(base);

    const lost: string[] = [];
    for (const [file, source] of sources) {
      if (!file.includes(`${path.sep}src${path.sep}`) || !source.includes("<style scoped>")) continue;
      const own = template(source);
      const classes = [...scopedBlock(source).matchAll(/^\.([a-zA-Z][\w-]*)/gm)].map((m) => m[1]);
      for (const name of new Set(classes)) {
        if (new RegExp(`\\b${name}\\b`).test(own) || inBase(name)) continue;
        const usedElsewhere = [...sources].some(
          ([other, otherSource]) =>
            other !== file && new RegExp(`\\b${name}\\b`).test(template(otherSource)),
        );
        if (usedElsewhere) lost.push(`${rel(file)}: .${name}`);
      }
    }
    expect(lost).toEqual([]);
  });
});
