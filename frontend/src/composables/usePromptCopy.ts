/**
 * 复制提示词正文：含 `{{变量}}` 时先弹窗填值，再复制。
 *
 * 从 PromptsView 抽出来：这段是纯流程（提取变量 → 填值 → 复制），
 * 与页面布局无关，抽出来才能测。
 */
import { t } from "@/i18n";
import { copyText } from "@/lib/clipboard";
import { fillTemplateAction } from "@/lib/template-fill";
import { extractTemplateVars, fillTemplate } from "@/lib/template-vars";

export type CopyResult = "copied" | "canceled" | "failed";

export interface PromptCopyOptions {
  /** 复制实现，测试时注入。 */
  copy?: (text: string) => Promise<boolean>;
  /** 打开填值弹窗，返回用户填的值；取消返回 null。 */
  fill?: (title: string, vars: string[], hint: string) => Promise<Record<string, string> | null>;
}

export function usePromptCopy(options: PromptCopyOptions = {}) {
  const copy = options.copy ?? copyText;
  const fill = options.fill ?? fillTemplateAction;

  /**
   * 复制正文。取消填值不算失败，调用方据此决定要不要提示。
   * 留空的变量保留占位符，方便下次继续填。
   */
  const copyBody = async (body: string): Promise<CopyResult> => {
    let text = body;
    const vars = extractTemplateVars(body);
    if (vars.length) {
      const values = await fill(t("prompts.fill_template"), vars, t("prompts.fill_template_hint"));
      if (!values) return "canceled";
      text = fillTemplate(body, values);
    }
    return (await copy(text)) ? "copied" : "failed";
  };

  return { copyBody };
}
