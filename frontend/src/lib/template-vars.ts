/**
 * 提示词里的模板变量：`{{ 变量名 }}`。
 *
 * 只做最小语法：双花括号、变量名允许中文、字母、数字、下划线、点与连字符。
 * 三花括号或其它模板语法一律不动 —— 提示词常含代码片段，不能擅自解析。
 */
const VAR_PATTERN = /\{\{\s*([\p{L}\p{N}_.-]+)\s*\}\}/gu;

/** 按出现顺序去重返回变量名。 */
export function extractTemplateVars(body: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const match of String(body || "").matchAll(VAR_PATTERN)) {
    const name = match[1];
    if (!name || seen.has(name)) continue;
    seen.add(name);
    out.push(name);
  }
  return out;
}

/**
 * 用给定值替换变量；空值或缺失的变量保留 `{{name}}` 原样，
 * 方便用户填完一部分后再次复制。
 */
export function fillTemplate(body: string, values: Record<string, string>): string {
  return String(body || "").replace(VAR_PATTERN, (whole, name: string) => {
    const value = values[name];
    return value === undefined || value.trim() === "" ? whole : value;
  });
}
