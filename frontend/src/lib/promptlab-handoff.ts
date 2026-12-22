/**
 * 提示词页 → 提示词优化页 的一次性交接。
 *
 * 用内存变量而不是 query 传递正文：正文可能几千字，塞进 hash 既难看又有长度风险；
 * 路由上只留 `?prompt=<id>` 作为可分享的深链（取不到交接内容时按 id 回查）。
 * `take` 取完即清，刷新页面后不会重复载入上一次的内容。
 */

export interface PromptLabHandoff {
  /** 来自提示词库时带上 id：保存走「另存为新版本」，否则走「存为提示词」。 */
  promptId: string;
  /** 交接的是哪一个版本（如 "v2"）——「保存」按它覆盖，避免覆盖错版本；空 = 后端取展示版本。 */
  tag?: string;
  title: string;
  body: string;
  category: string;
  tags: string[];
}

let pending: PromptLabHandoff | null = null;

/** 存一份待交接内容；后写的覆盖先写的（用户点了哪条就是哪条）。 */
export function handOffToPromptLab(payload: PromptLabHandoff): void {
  pending = {
    promptId: payload.promptId ?? "",
    tag: payload.tag ?? "",
    title: payload.title ?? "",
    body: payload.body ?? "",
    category: payload.category ?? "",
    tags: [...(payload.tags ?? [])],
  };
}

/** 取走待交接内容；没有就返回 null。 */
export function takePromptLabHandoff(): PromptLabHandoff | null {
  const value = pending;
  pending = null;
  return value;
}

/** 只查看当前有没有待交接内容（测试与调试用）。 */
export function hasPromptLabHandoff(): boolean {
  return pending !== null;
}
