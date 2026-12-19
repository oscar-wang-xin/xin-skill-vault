/**
 * 「示例」按钮的三个样本：差 / 中 / 好。
 *
 * 三份都是真提示词而不是演示文案，点一下就能看到规则引擎在不同水平上的判读。
 * 中英各一份，跟着界面语言走。
 */
export interface PromptLabSample {
  id: "bad" | "mid" | "good";
  body: string;
}

const ZH: PromptLabSample[] = [
  {
    id: "bad",
    body:
      "你好，请帮我写点关于新功能的东西，尽量简洁一点，不要太长，要吸引人，一定要认真写，谢谢！",
  },
  {
    id: "mid",
    body: `你是产品运营，请把这次更新的内容整理成一段发布说明。

要求：
- 面向老用户，不需要重新介绍基本功能
- 尽量详细一些
- 不要写成广告
- 字数控制在 300 字以内

## 输出格式
分三小段：更新了什么、为什么重要、接下来还有什么。`,
  },
  {
    id: "good",
    body: `你是资深的 B2B 产品文案，擅长把技术卖点改写成客户听得懂的话。

## 任务
把 {{产品特性}} 改写成 3 条面向采购负责人的卖点，每条不超过 25 字。

## 约束
- 只用给定信息，不要补充原文没有的数据
- 每条都要有可验证的细节，不要堆砌形容词
- 信息不足时直接说明，不要编造

## 输入
{{产品特性}}
{{目标客户}}

## 输出格式
返回 JSON，字段为 points，其中每项包含 title 与 reason：
{
  "points": [{ "title": "卖点", "reason": "对应的原文依据" }]
}`,
  },
];

const EN: PromptLabSample[] = [
  {
    id: "bad",
    body: "Hi, please write something about our new feature, keep it short, make it engaging, thanks!",
  },
  {
    id: "mid",
    body: `You are a product marketer. Turn this release into a short announcement.

Rules:
- Audience: existing customers, no need to re-explain basics
- Try to be detailed
- Do not sound like an ad
- Keep it under 300 words

## Output format
Three short paragraphs: what changed, why it matters, what comes next.`,
  },
  {
    id: "good",
    body: `You are a senior technical editor who turns raw changelog entries into release notes for enterprise customers.

## Task
Rewrite {{changelog_entries}} into release notes with three sections: Summary, Upgrade Steps, Known Issues.

## Input
{{changelog_entries}}
{{target_version}}

## Constraints
- Use only facts stated in the changelog, do not invent behaviour
- Every bullet must reference the ticket id from the input
- If the input does not mention a detail, write Unknown instead of guessing

## Output format
Return markdown with the three headings, one bullet per change. Total length must stay under 400 words.

## Example
Input "fix login timeout on SSO", output a Summary bullet naming the affected SSO flow and the ticket id.`,
  },
];

/** 按当前语言取三份样本；语言不在表里时回落中文。 */
export function promptLabSamples(locale: string): PromptLabSample[] {
  return locale === "en" ? EN : ZH;
}
