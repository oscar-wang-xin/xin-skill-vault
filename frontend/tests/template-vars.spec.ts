import { describe, expect, it } from "vitest";

import { extractTemplateVars, fillTemplate } from "../src/lib/template-vars";

describe("extractTemplateVars", () => {
  it("按出现顺序去重", () => {
    expect(extractTemplateVars("{{name}} 与 {{topic}}，再说 {{name}}")).toEqual(["name", "topic"]);
  });

  it("支持中文与点号变量名", () => {
    expect(extractTemplateVars("{{项目名}}/{{user.name}}")).toEqual(["项目名", "user.name"]);
  });

  it("忽略花括号里的空白", () => {
    expect(extractTemplateVars("{{  name  }}")).toEqual(["name"]);
  });

  it("没有变量时返回空数组", () => {
    expect(extractTemplateVars("普通正文")).toEqual([]);
    expect(extractTemplateVars("")).toEqual([]);
  });

  it("不误伤代码里的双花括号", () => {
    // 空变量名或含空格/括号的内容不算变量。
    expect(extractTemplateVars("{{}} {{ a b }} {{ obj.get() }}")).toEqual([]);
  });
});

describe("fillTemplate", () => {
  it("替换已填变量", () => {
    expect(fillTemplate("你好 {{name}}", { name: "阿毛" })).toBe("你好 阿毛");
  });

  it("空值与缺失的变量保留原样", () => {
    expect(fillTemplate("{{a}}-{{b}}", { a: "1", b: "  " })).toBe("1-{{b}}");
    expect(fillTemplate("{{a}}", {})).toBe("{{a}}");
  });

  it("同一变量出现多次全部替换", () => {
    expect(fillTemplate("{{x}}{{x}}", { x: "7" })).toBe("77");
  });
});
