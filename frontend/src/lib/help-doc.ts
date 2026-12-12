/**
 * 使用帮助正文。
 *
 * 唯一源是仓库根的 `docs/help.md`——软件内、GitHub、介绍页读的是同一份，
 * 避免三处各写一份然后互相漂移。Vite 的 `?raw` 把它原样打进包里。
 */
import raw from "../../../docs/help.md?raw";

export const HELP_MARKDOWN: string = raw;

/** 帮助文档的标题行，用于面板头部。 */
export function helpTitle(markdown: string = HELP_MARKDOWN): string {
  const first = markdown.split("\n").find((line) => line.startsWith("# "));
  return first ? first.replace(/^#\s+/, "").trim() : "使用帮助";
}

/** 从「适用版本 **x.y.z**」里取出版本号，用于和当前版本比对。 */
export function helpVersion(markdown: string = HELP_MARKDOWN): string {
  const match = markdown.match(/适用版本\s*\*\*([0-9]+\.[0-9]+\.[0-9]+)\*\*/);
  return match ? match[1] : "";
}
