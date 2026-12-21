/**
 * 打开外部链接的统一反馈。
 *
 * 后端已经会在协议校验失败时回 `blocked`，但「被前端拦下」和「系统打不开」
 * 是两件事：前者要把被拦的 URL 明确显示出来（用户还能复制到浏览器里），
 * 后者才该让用户去查系统浏览器。所以文案与分支都收在这里，
 * 页面只负责给出「系统打不开」时的兜底措辞。
 */
import { t } from "@/i18n";

import { openExternalURL, type OpenExternalResult } from "@/services/vault";

export interface ExternalLinkToaster {
  (text: string, tone?: "ok" | "warn" | "danger" | "info"): void;
}

/** 被拦 / 打不开时的提示文案；成功返回空串（调用方不用说话）。 */
export function openExternalFailureText(
  result: Exclude<OpenExternalResult, "ok">,
  url: string,
  fallback = "",
): string {
  if (result === "blocked") return t("common.link_blocked_https_only", { url });
  return fallback || t("common.link_open_failed", { url });
}

/**
 * 打开外部链接；失败时统一 toast。
 *
 * 返回结果，方便调用方在「打开了」时继续做别的事（例如关掉弹窗）。
 */
export async function openExternalWithToast(
  url: string,
  toast: ExternalLinkToaster,
  fallback = "",
): Promise<OpenExternalResult> {
  const result = await openExternalURL(url);
  if (result === "ok") return result;
  toast(openExternalFailureText(result, url, fallback), "warn");
  return result;
}
