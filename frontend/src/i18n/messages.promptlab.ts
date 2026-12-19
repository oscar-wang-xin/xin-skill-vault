/**
 * 提示词优化（Prompt Lab）的 key-based 文案。
 *
 * 规则只有 Go 一处实现，界面上每条 finding 的标题与说明都在这里按 rule id 拼：
 * `promptlab.rule.T01.title` / `promptlab.rule.T01.why`。
 */
import type { Message } from "./types";

export const promptlabMessages = {
  /* ---------- 页头与工具条 ---------- */
  "promptlab.summary": {
    zh: "体检提示词的结构完备度：缺什么、为什么加、加了什么，都能看见。纯规则引擎，不联网、不调模型。",
    en: "Check a prompt's structural completeness: what is missing, why it matters, and what gets added. Pure rule engine — no network, no model.",
  },
  "promptlab.load_from_library": { zh: "从提示词库载入", en: "Load from library" },
  "promptlab.sample": { zh: "示例", en: "Sample" },
  "promptlab.sample_bad": { zh: "差 · 只有愿望", en: "Weak · wishes only" },
  "promptlab.sample_mid": { zh: "中 · 有格式没兜底", en: "Fair · format, no fallback" },
  "promptlab.sample_good": { zh: "好 · 结构完整", en: "Strong · complete structure" },
  "promptlab.clear": { zh: "清空", en: "Clear" },
  "promptlab.editor_label": { zh: "原始提示词", en: "Original prompt" },
  "promptlab.editor_placeholder": {
    zh: "把提示词贴进来，或者从提示词库载入…",
    en: "Paste a prompt here, or load one from the library…",
  },
  "promptlab.chars": { zh: "{count} 字", en: "{count} characters" },
  "promptlab.tokens": { zh: "约 {count} token", en: "about {count} tokens" },

  /* ---------- 视图与操作 ---------- */
  "promptlab.view_origin": { zh: "原始", en: "Original" },
  "promptlab.view_result": { zh: "优化后", en: "Optimised" },
  "promptlab.view_diff": { zh: "对比", en: "Diff" },
  "promptlab.adopt": { zh: "采纳", en: "Apply" },
  "promptlab.adopt_all": { zh: "全部采纳", en: "Apply all" },
  "promptlab.template_btn": { zh: "按模板重排", en: "Reflow to template" },
  "promptlab.template_tip": {
    zh: "按标准结构重排：只搬原句、补上缺失的小节标题，不改写内容，可以撤销。",
    en: "Reflow into the standard structure: only moves your sentences and adds missing section headings — no rewriting, and you can undo it.",
  },
  "promptlab.template_applied": {
    zh: "已按模板重排，可在「对比」里看改动",
    en: "Reflowed to the template — check the Diff tab",
  },
  "promptlab.template_noop": {
    zh: "不用重排：这段已经有分节标题了",
    en: "Nothing to reflow — this prompt already has sections",
  },
  "promptlab.undo": { zh: "撤销", en: "Undo" },
  "promptlab.copy": { zh: "复制", en: "Copy" },
  "promptlab.copied": { zh: "已复制到剪贴板", en: "Copied to clipboard" },
  "promptlab.copy_failed": { zh: "复制失败，请手动选中复制", en: "Copy failed — select the text and copy manually" },
  "promptlab.save_new_version": { zh: "另存为新版本", en: "Save as new version" },
  "promptlab.save_as_prompt": { zh: "存为提示词", en: "Save as prompt" },
  "promptlab.save_form_title": { zh: "标题", en: "Title" },
  "promptlab.save_form_title_placeholder": { zh: "给这条提示词起个名字", en: "Name this prompt" },
  "promptlab.save_form_category": { zh: "分类", en: "Category" },
  "promptlab.save_form_tags": { zh: "标签", en: "Tags" },
  "promptlab.save_form_tags_placeholder": { zh: "用逗号分隔，例如：文案, 复盘", en: "Comma separated, e.g. copy, retro" },
  "promptlab.save_form_note": { zh: "版本说明", en: "Version note" },
  "promptlab.save_form_note_placeholder": { zh: "这一版改了什么（可留空）", en: "What changed in this version (optional)" },
  "promptlab.save_confirm": { zh: "保存", en: "Save" },
  "promptlab.save_cancel": { zh: "取消", en: "Cancel" },
  "promptlab.saved_prompt": { zh: "已存为提示词：{title}", en: "Saved as prompt: {title}" },
  "promptlab.saved_new_version": { zh: "已另存为新版本：{title}", en: "Saved as a new version: {title}" },
  "promptlab.save_failed": { zh: "保存失败：{reason}", en: "Save failed: {reason}" },
  "promptlab.save_failed_unknown": { zh: "后端没有返回结果", en: "the backend returned nothing" },
  "promptlab.save_needs_title": { zh: "请先填写标题", en: "Title is required" },
  "promptlab.save_needs_body": { zh: "正文还是空的，没有内容可保存", en: "The body is empty — nothing to save" },
  "promptlab.save_unchanged": {
    zh: "正文没有改动，请先编辑内容或填写版本说明",
    en: "No changes to the prompt — edit it or add a version note",
  },
  "promptlab.loaded_from_library": { zh: "已载入：{title}", en: "Loaded: {title}" },
  "promptlab.loaded_sample": { zh: "已载入示例", en: "Sample loaded" },
  "promptlab.library_empty": { zh: "提示词库还是空的", en: "The prompt library is empty" },
  "promptlab.library_empty_hint": {
    zh: "先去「提示词」页建一条，或者直接在这里粘贴正文。",
    en: "Create one on the Prompts page first, or just paste text here.",
  },

  /* ---------- 体检结果 ---------- */
  "promptlab.result_title": { zh: "体检结果", en: "Review" },
  "promptlab.score_unit": { zh: "{score} 分 · {level}", en: "{score} · {level}" },
  "promptlab.potential": { zh: "采纳全部可到 {score} 分", en: "Apply all fixes → {score}" },
  "promptlab.potential_gain": { zh: "（+{delta}）", en: "(+{delta})" },
  "promptlab.potential_none": { zh: "没有可自动修的问题", en: "Nothing left to auto-fix" },
  "promptlab.disclaimer": {
    zh: "分数只反映结构完备度，不代表这段提示词能不能答对。",
    en: "The score reflects structural completeness only — it does not predict answer quality.",
  },
  "promptlab.findings_empty": { zh: "没有发现问题", en: "No issues found" },
  "promptlab.reviewing": { zh: "正在体检…", en: "Reviewing…" },
  "promptlab.findings_count": { zh: "{count} 条问题", en: "{count} issues" },
  "promptlab.fix_available": { zh: "可自动修", en: "Auto-fixable" },
  "promptlab.vars_title": { zh: "占位符", en: "Placeholders" },

  /* ---------- 空态 ---------- */
  "promptlab.empty_title": { zh: "还没有可体检的提示词", en: "Nothing to review yet" },
  "promptlab.empty_hint": {
    zh: "左边贴一段提示词，或者点「示例」看三个不同水平的样本。输入停顿 250ms 后自动体检。",
    en: "Paste a prompt on the left, or hit Sample to see three prompts of different quality. Review runs 250ms after you stop typing.",
  },
  "promptlab.empty_code_title": { zh: "代码块不参与检查", en: "Code blocks are skipped" },
  "promptlab.empty_code_hint": {
    zh: "``` 围起来的内容不会被误判，也不会被自动改写。",
    en: "Anything inside ``` fences is never flagged and never rewritten.",
  },

  /* ---------- diff ---------- */
  "promptlab.diff_empty": { zh: "原始与优化后完全一致", en: "Original and optimised are identical" },
  "promptlab.diff_added": { zh: "新增", en: "added" },
  "promptlab.diff_removed": { zh: "删除", en: "removed" },
  "promptlab.diff_changed": { zh: "修改", en: "changed" },
  "promptlab.diff_summary": { zh: "+{added} −{removed} ~{changed} 行", en: "+{added} −{removed} ~{changed} lines" },

  /* ---------- toast ---------- */
  "promptlab.applied_one": { zh: "已采纳 1 处改动", en: "Applied 1 change" },
  "promptlab.applied_many": { zh: "已采纳 {count} 处改动", en: "Applied {count} changes" },
  "promptlab.applied_none": { zh: "没有可自动修的问题", en: "Nothing left to auto-fix" },
  "promptlab.undone": { zh: "已撤销", en: "Undone" },
  "promptlab.undo_empty": { zh: "没有可撤销的改动", en: "Nothing to undo" },
  "promptlab.service_unavailable": {
    zh: "后端服务不可用，体检需要桌面端",
    en: "Backend unavailable — review needs the desktop app",
  },
  "promptlab.review_stale": {
    zh: "文字刚刚有改动，正在重新体检，请稍后再采纳",
    en: "The prompt just changed — re-reviewing now; try again in a moment",
  },

  /* ---------- 维度 ---------- */
  "promptlab.dim.task": { zh: "目标", en: "Task" },
  "promptlab.dim.output": { zh: "输出契约", en: "Output" },
  "promptlab.dim.constraint": { zh: "约束与边界", en: "Constraints" },
  "promptlab.dim.context": { zh: "上下文与示例", en: "Context" },
  "promptlab.dim.precision": { zh: "精确性", en: "Precision" },
  "promptlab.dim.structure": { zh: "结构稳健", en: "Structure" },

  /* ---------- 可借鉴（L1 语料检索） ---------- */
  "promptlab.suggest_title": { zh: "可借鉴", en: "Worth borrowing" },
  "promptlab.suggest_tip": { zh: "技巧", en: "Tip" },
  "promptlab.suggest_library": { zh: "我的提示词", en: "My prompt" },
  "promptlab.suggest_copy": { zh: "复制", en: "Copy" },
  "promptlab.suggest_copied": { zh: "已复制到剪贴板", en: "Copied to clipboard" },

  /* ---------- 本地模型（L2） ---------- */
  "promptlab.local_model": { zh: "本地模型", en: "Local model" },
  "promptlab.local_model_none": { zh: "未检测到本地模型", en: "No local model" },
  "promptlab.local_model_none_tip": {
    zh: "只探测本机 127.0.0.1 上的 Ollama / llama.cpp / LM Studio，不上传任何数据；不装也能用规则体检。",
    en: "Only probes Ollama / llama.cpp / LM Studio on 127.0.0.1 — nothing is uploaded. The rule review works without it.",
  },
  "promptlab.model_rewrite": { zh: "模型改写", en: "Rewrite with model" },
  "promptlab.model_rewriting": { zh: "改写中…", en: "Rewriting…" },
  "promptlab.model_rewrite_tip": {
    zh: "让本地模型按这条诊断改这一句，改完再过一遍闸门（占位符不丢、不多出错误、分数至少 +2）才采纳。",
    en: "Let the local model rewrite this sentence for the finding, then gate it (placeholders kept, no new errors, score at least +2) before keeping it.",
  },
  "promptlab.polish_applied": { zh: "已改写：{before} → {after} 分", en: "Rewritten: {before} → {after}" },
  "promptlab.polish_failed": { zh: "模型改写失败", en: "Rewrite failed" },
  "promptlab.polish_reason_no_gain": {
    zh: "分数没有提高（{before} → {after}），已保留原文",
    en: "No score gain ({before} → {after}) — original kept",
  },
  "promptlab.polish_reason_new_error": {
    zh: "改写引入了新的错误（{before} → {after}），已保留原文",
    en: "The rewrite introduced a new error ({before} → {after}) — original kept",
  },
  "promptlab.polish_reason_vars_lost": {
    zh: "改写丢了占位符（{before} → {after}），已保留原文",
    en: "The rewrite dropped a placeholder ({before} → {after}) — original kept",
  },
  "promptlab.polish_reason_empty_reply": {
    zh: "模型没有返回内容，已保留原文",
    en: "The model returned nothing — original kept",
  },
  "promptlab.polish_reason_too_long": {
    zh: "这一句太长，不适合交给模型，已保留原文",
    en: "This sentence is too long for the model — original kept",
  },
  "promptlab.polish_rejected": {
    zh: "改写未通过闸门（{before} → {after}），已保留原文",
    en: "The rewrite did not pass the gate ({before} → {after}) — original kept",
  },

  /* ---------- 主题标签（检索命中的主题） ---------- */
  "promptlab.topic.task": { zh: "任务目标", en: "Task" },
  "promptlab.topic.structure": { zh: "结构", en: "Structure" },
  "promptlab.topic.output": { zh: "输出格式", en: "Output format" },
  "promptlab.topic.role": { zh: "角色", en: "Role" },
  "promptlab.topic.fallback": { zh: "信息不足", en: "Missing info" },
  "promptlab.topic.constraint": { zh: "约束", en: "Constraints" },
  "promptlab.topic.precision": { zh: "精确", en: "Precision" },
  "promptlab.topic.concision": { zh: "精简", en: "Concision" },
  "promptlab.topic.input": { zh: "输入", en: "Input" },
  "promptlab.topic.example": { zh: "示例", en: "Example" },
  "promptlab.topic.variable": { zh: "变量", en: "Variables" },

  /* ---------- 规则 ---------- */
  "promptlab.rule.T01.title": { zh: "缺少任务动词", en: "No task verb" },
  "promptlab.rule.T01.why": {
    zh: "前 200 字里没有说清要做什么（写 / 分析 / 提取…），模型只能猜你的意图。",
    en: "The first 200 characters never say what to do (write / analyze / extract…), so the model has to guess.",
  },
  "promptlab.rule.T02.title": { zh: "长文没有任何结构", en: "Long text, no structure" },
  "promptlab.rule.T02.why": {
    zh: "超过 600 字却既没有标题也没有列表，要求容易被埋没，建议按小节拆开。",
    en: "Over 600 characters with neither headings nor lists — requirements get buried. Split it into sections.",
  },
  "promptlab.rule.T03.title": { zh: "没有输出格式", en: "No output format" },
  "promptlab.rule.T03.why": {
    zh: "没说用什么形式返回，结果形状全靠猜。点「采纳」可以补一个占位小节。",
    en: "Nothing says what shape the answer should take. Apply to add a placeholder section.",
  },
  "promptlab.rule.T04.title": { zh: "要 JSON 却没给字段", en: "JSON asked, fields missing" },
  "promptlab.rule.T04.why": {
    zh: "要求了 JSON，但没给字段名或示例，模型只能自己编一套键名。",
    en: "JSON is required but no field names or example are given, so the model invents its own keys.",
  },
  "promptlab.rule.T05.title": { zh: "没有角色设定", en: "No role given" },
  "promptlab.rule.T05.why": {
    zh: "没交代「你是谁」。很多任务不需要，加上通常更稳。",
    en: "It never says who the model should be. Often optional, usually helps.",
  },
  "promptlab.rule.C01.title": { zh: "没写信息不足怎么办", en: "No fallback for missing info" },
  "promptlab.rule.C01.why": {
    zh: "没说信息不够时该怎么做，模型往往会编。点「采纳」可以补一句兜底。",
    en: "Nothing says what to do when information is missing, so the model tends to make it up. Apply to add a fallback line.",
  },
  "promptlab.rule.C02.title": { zh: "只有禁止没有要求", en: "Only prohibitions" },
  "promptlab.rule.C02.why": {
    zh: "满篇「不要 X」，却没说要什么。改成正面要求，模型才知道该往哪走。",
    en: "Lots of do-nots but no do. Stating what you want beats listing what you don't.",
  },
  "promptlab.rule.C03.title": { zh: "成对矛盾", en: "Contradictory constraints" },
  "promptlab.rule.C03.why": {
    zh: "两条要求互相打架，模型只能任选一条，结果不可控。删掉其中一条再体检。",
    en: "Two requirements contradict each other; the model will pick one and the result is a coin flip.",
  },
  "promptlab.rule.C04.title": { zh: "约束散落各处", en: "Constraints scattered" },
  "promptlab.rule.C04.why": {
    zh: "同类约束分散在三处以上，容易被漏读，建议合并到一个小节。",
    en: "The same kind of constraint appears in three or more places — easy to miss. Merge them into one section.",
  },
  "promptlab.rule.P01.title": { zh: "模糊词", en: "Vague wording" },
  "promptlab.rule.P01.why": {
    zh: "「尽量 / 大约 / 适当」这类词没法验收，换成具体数字或范围。",
    en: "Words like roughly / maybe / appropriate cannot be checked. Replace them with numbers or ranges.",
  },
  "promptlab.rule.P02.title": { zh: "空强调词", en: "Empty emphasis" },
  "promptlab.rule.P02.why": {
    zh: "「务必 / 认真 / 非常」不携带信息，删掉不影响要求。点「采纳」可以直接删。",
    en: "Words like really / carefully / definitely carry no information. Apply to delete.",
  },
  "promptlab.rule.P03.title": { zh: "客套话", en: "Filler courtesy" },
  "promptlab.rule.P03.why": {
    zh: "「你好 / 请帮我 / 谢谢」对结果没有影响，删掉更省上下文。点「采纳」可以直接删。",
    en: "Greetings and thanks do not change the answer; removing them saves context. Apply to delete.",
  },
  "promptlab.rule.P04.title": { zh: "重复句", en: "Duplicate sentences" },
  "promptlab.rule.P04.why": {
    zh: "两句话归一化后几乎一样，重复占用上下文。点「采纳」删掉后出现的那句。",
    en: "Two sentences say the same thing after normalisation. Apply to delete the later one.",
  },
  "promptlab.rule.P05.title": { zh: "开头指代不清", en: "Unclear opening reference" },
  "promptlab.rule.P05.why": {
    zh: "开头就用「它 / 这个」这类代词，但前面还没交代指的是什么。",
    en: "The opening sentence uses a pronoun like it / this before anything has been introduced.",
  },
  "promptlab.rule.E01.title": { zh: "没说明输入是什么", en: "No input described" },
  "promptlab.rule.E01.why": {
    zh: "没说输入从哪来，也没有 {{占位符}}。点「采纳」可以补一个占位小节。",
    en: "Nothing says where the input comes from, and there is no {{placeholder}}. Apply to add a placeholder section.",
  },
  "promptlab.rule.E02.title": { zh: "该给例子没给", en: "No example given" },
  "promptlab.rule.E02.why": {
    zh: "分类 / 抽取 / 改写 / 格式化类任务，给一个例子比多写三句要求更管用。",
    en: "For classify / extract / rewrite / format tasks, one example beats three extra sentences of instructions.",
  },
  "promptlab.rule.E03.title": { zh: "输入没有分隔", en: "Input not delimited" },
  "promptlab.rule.E03.why": {
    zh: "正文里嵌了「以下是…」的内容，却没用 ``` 或尖括号包起来，边界不清。",
    en: "Input is pasted inline after phrases like Here is… without a fence or angle brackets, so the boundary is unclear.",
  },
  "promptlab.rule.E04.title": { zh: "写死的数据", en: "Hard-coded literals" },
  "promptlab.rule.E04.why": {
    zh: "要求里写死了日期或长数字，换个时间就得改提示词，建议抽成 {{变量}}。",
    en: "A date or long number is baked into the requirement; change the date and you must rewrite the prompt. Extract it into a {{variable}}.",
  },
  "promptlab.rule.H01.title": { zh: "空白与不可见字符", en: "Whitespace and invisible characters" },
  "promptlab.rule.H01.why": {
    zh: "有零宽字符、全角空格或三个以上连续空行。点「采纳」可以清掉（代码块不动）。",
    en: "Zero-width characters, full-width spaces or runs of blank lines. Apply to clean them up (code blocks untouched).",
  },
  "promptlab.rule.H02.title": { zh: "标点不统一", en: "Punctuation issues" },
  "promptlab.rule.H02.why": {
    zh: "中文句子里混进了英文标点，或者引号没配对。",
    en: "English punctuation inside a Chinese sentence, or unbalanced quotes.",
  },
  "promptlab.rule.H03.title": { zh: "中英指令混写", en: "Mixed instruction languages" },
  "promptlab.rule.H03.why": {
    zh: "中英文指令混在一起（「请」和 please 同时出现），容易被读成两套要求。",
    en: "Instructions are mixed across Chinese and English (请 and please together), which can read as two sets of rules.",
  },
} as const satisfies Record<string, Message>;
