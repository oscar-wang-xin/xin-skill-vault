/**
 * 提示词优化页的骨架行为。
 *
 * 规则引擎在 Go 那边（internal/promptlab 有自己的测试），这里只钉界面契约：
 * 空态不报错、防抖后调一次体检、采纳直接用后端返回的文本 + 体检、
 * 点问题要在 textarea 里选中原文（字节偏移要换算成下标）。
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { t } from "@/i18n";
import { PROMPT_LAB_DRAFT_KEY } from "@/lib/promptlab-draft";
import { handOffToPromptLab } from "@/lib/promptlab-handoff";

const toast = vi.fn();

vi.mock("@/stores/ui", () => ({
  useUiStore: () => ({ toast }),
}));

vi.mock("vue-router", () => ({
  useRoute: () => ({ query: {} }),
}));

const reviewPrompt = vi.fn();
const applyPromptFix = vi.fn();
const applyAllPromptFixes = vi.fn();
const applyPromptTemplate = vi.fn();
const suggestPromptTips = vi.fn();
const listPrompts = vi.fn();
const listPromptCategories = vi.fn();
const createPrompt = vi.fn();
const updatePrompt = vi.fn();

vi.mock("@/services/vault", () => ({
  reviewPrompt: (...args: unknown[]) => reviewPrompt(...args),
  applyPromptFix: (...args: unknown[]) => applyPromptFix(...args),
  applyAllPromptFixes: (...args: unknown[]) => applyAllPromptFixes(...args),
  applyPromptTemplate: (...args: unknown[]) => applyPromptTemplate(...args),
  suggestPromptTips: (...args: unknown[]) => suggestPromptTips(...args),
  listPrompts: (...args: unknown[]) => listPrompts(...args),
  listPromptCategories: (...args: unknown[]) => listPromptCategories(...args),
  createPrompt: (...args: unknown[]) => createPrompt(...args),
  updatePrompt: (...args: unknown[]) => updatePrompt(...args),
  serviceErrorText: () => "后端没有返回结果",
}));

import PromptLabView from "@/views/PromptLabView.vue";

const DIMS = [
  { key: "task", got: 25, max: 25 },
  { key: "output", got: 6, max: 20 },
  { key: "constraint", got: 11, max: 15 },
  { key: "context", got: 10, max: 15 },
  { key: "precision", got: 13, max: 15 },
  { key: "structure", got: 10, max: 10 },
];

function reviewPayload(overrides: Record<string, unknown> = {}) {
  return {
    score: 75,
    level: "B",
    potential: 89,
    dims: DIMS,
    findings: [
      {
        rule: "T03",
        severity: "warn",
        spanStart: -1,
        spanEnd: -1,
        occurrence: 0,
        fix: { kind: "insert", auto: true },
      },
      {
        rule: "P03",
        severity: "info",
        spanStart: 9,
        spanEnd: 18,
        quote: "请帮我",
        occurrence: 0,
        fix: { kind: "delete", auto: true },
      },
      {
        rule: "P01",
        severity: "warn",
        spanStart: 21,
        spanEnd: 27,
        quote: "尽量",
        occurrence: 0,
      },
    ],
    stats: { chars: 18, lines: 1, paragraphs: 1, estTokens: 12, hasHeading: false, hasList: false },
    vars: [],
    ...overrides,
  };
}

const TEXT = "你好，请帮我写点东西，尽量简洁";

beforeEach(() => {
  vi.useFakeTimers();
  // 草稿存在 localStorage 里，测试之间不能串。
  localStorage.clear();
  toast.mockReset();
  reviewPrompt.mockReset().mockResolvedValue(reviewPayload());
  applyPromptFix.mockReset();
  applyAllPromptFixes.mockReset();
  applyPromptTemplate.mockReset();
  listPrompts.mockReset().mockResolvedValue([]);
  suggestPromptTips.mockReset().mockResolvedValue([]);
  listPromptCategories.mockReset().mockResolvedValue([]);
  createPrompt.mockReset();
  updatePrompt.mockReset();
});

afterEach(() => {
  vi.useRealTimers();
});

async function typeInto(wrapper: ReturnType<typeof mount>, value: string) {
  const textarea = wrapper.find("textarea.pl-textarea");
  await textarea.setValue(value);
  vi.advanceTimersByTime(300);
  await flushPromises();
}

describe("prompt lab view", () => {
  it("starts with a guidance empty state instead of an error", async () => {
    const wrapper = mount(PromptLabView);
    await flushPromises();

    expect(wrapper.find(".pl-side .empty").exists()).toBe(true);
    expect(wrapper.find(".pl-score").exists()).toBe(false);
    expect(reviewPrompt).not.toHaveBeenCalled();
    // 没内容时「全部采纳」不可点
    const adoptAll = wrapper.findAll(".pl-side-head .btn").at(-1);
    expect(adoptAll?.attributes("disabled")).toBeDefined();
  });

  it("reviews once after the debounce and renders score, dims and findings", async () => {
    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    expect(reviewPrompt).toHaveBeenCalledTimes(1);
    expect(reviewPrompt).toHaveBeenCalledWith(TEXT);
    expect(wrapper.find(".pl-score-box").text()).toBe("75");
    expect(wrapper.findAll(".pl-dim").length).toBe(6);
    // findings 三条：T03 / P01 / P03
    expect(wrapper.findAll(".pl-finding").length).toBe(3);
    // 有 fix 的才有「采纳」按钮（T03 与 P03），P01 只提示
    expect(wrapper.findAll(".pl-finding .btn").length).toBe(2);
    expect(wrapper.find(".pl-potential").text()).toContain("89");
  });

  it("debounces rapid typing into a single call", async () => {
    const wrapper = mount(PromptLabView);
    const textarea = wrapper.find("textarea.pl-textarea");
    await textarea.setValue("a");
    vi.advanceTimersByTime(100);
    await textarea.setValue("ab");
    vi.advanceTimersByTime(100);
    await textarea.setValue("abc");
    vi.advanceTimersByTime(300);
    await flushPromises();

    expect(reviewPrompt).toHaveBeenCalledTimes(1);
    expect(reviewPrompt).toHaveBeenCalledWith("abc");
  });

  it("adopts a fix using the text and review returned by the backend", async () => {
    applyPromptFix.mockResolvedValue({
      text: "你好，写点东西，尽量简洁",
      applied: ["P03"],
      changed: true,
      review: reviewPayload({ score: 79, potential: 89 }),
    });
    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);
    reviewPrompt.mockClear();

    // 第二条 finding 是 P03（带 delete 修复）
    await wrapper.findAll(".pl-finding .btn")[1].trigger("click");
    await flushPromises();

    expect(applyPromptFix).toHaveBeenCalledWith(TEXT, "P03", 0);
    // 直接用返回的 review，不再多调一次体检
    expect(reviewPrompt).not.toHaveBeenCalled();
    expect((wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement).value).toBe(
      "你好，写点东西，尽量简洁",
    );
    expect(wrapper.find(".pl-score-box").text()).toBe("79");
    expect(toast).toHaveBeenCalled();
  });

  it("offers adopt for a non-auto fix and only counts auto fixes in adopt-all", async () => {
    reviewPrompt.mockResolvedValue(
      reviewPayload({
        findings: [
          {
            rule: "T03",
            severity: "warn",
            spanStart: -1,
            spanEnd: -1,
            occurrence: 0,
            // M2 起 E04 这类参数化改动也是 fix，但需要逐条确认（auto=false）
            fix: { kind: "replace", auto: false },
          },
          {
            rule: "P01",
            severity: "warn",
            spanStart: 21,
            spanEnd: 27,
            quote: "尽量",
            occurrence: 0,
          },
        ],
      }),
    );
    applyPromptFix.mockResolvedValue({
      text: "你好，请帮我写点东西，{{日期}}",
      applied: ["T03"],
      changed: true,
      review: reviewPayload({ score: 80, potential: 80 }),
    });

    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    // 非 auto 的 fix 也要有「采纳」按钮；没有 fix 的 P01 仍然只提示
    expect(wrapper.findAll(".pl-finding .btn").length).toBe(1);
    // 但「全部采纳」只收 auto 的，这条不算，按钮应不可点
    const adoptAll = wrapper.findAll(".pl-side-head .btn").at(-1);
    expect(adoptAll?.attributes("disabled")).toBeDefined();

    await wrapper.findAll(".pl-finding .btn")[0].trigger("click");
    await flushPromises();

    expect(applyPromptFix).toHaveBeenCalledWith(TEXT, "T03", 0);
    expect((wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement).value).toBe(
      "你好，请帮我写点东西，{{日期}}",
    );
    expect(wrapper.find(".pl-score-box").text()).toBe("80");
  });

  it("reflows the prompt to the template and switches to the diff view", async () => {
    const reflowed = "## 任务\n你好，请帮我写点东西，尽量简洁\n\n## 输入\n【待补充：要处理的内容从哪来？】\n";
    applyPromptTemplate.mockResolvedValue({
      text: reflowed,
      applied: ["TEMPLATE"],
      changed: true,
      review: reviewPayload({ score: 92, potential: 92 }),
    });

    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    await wrapper.find(".pl-template").trigger("click");
    await flushPromises();

    expect(applyPromptTemplate).toHaveBeenCalledWith(TEXT);
    // 改动的是整篇结构，直接切到「对比」让人看见搬了什么
    expect(wrapper.find(".pl-view-tab.active").text()).toBe(t("promptlab.view_diff"));
    expect(wrapper.find(".pl-diff").exists()).toBe(true);
    expect(wrapper.find(".pl-score-box").text()).toBe("92");
    expect(toast).toHaveBeenCalledWith(t("promptlab.template_applied"));
    // 可撤销：撤销按钮解锁，点回去拿到原文
    const undo = wrapper.findAll(".pl-side-head .btn")[0];
    expect(undo.attributes("disabled")).toBeUndefined();
  });

  it("does nothing when the prompt already has sections", async () => {
    applyPromptTemplate.mockResolvedValue({
      text: TEXT,
      applied: [],
      changed: false,
      review: reviewPayload(),
    });

    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    await wrapper.find(".pl-template").trigger("click");
    await flushPromises();

    expect(applyPromptTemplate).toHaveBeenCalledWith(TEXT);
    expect(toast).toHaveBeenCalledWith(t("promptlab.template_noop"));
    // 没有改动就留在原始视图，也不进撤销栈
    expect(wrapper.find(".pl-view-tab.active").text()).toBe(t("promptlab.view_origin"));
    const undo = wrapper.findAll(".pl-side-head .btn")[0];
    expect(undo.attributes("disabled")).toBeDefined();
  });

  it("selects the original text in the textarea when a finding is clicked", async () => {
    const wrapper = mount(PromptLabView, { attachTo: document.body });
    await typeInto(wrapper, TEXT);

    const textarea = wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement;
    // 先切到「优化后」视图，验证点击会自动切回可编辑视图
    await wrapper.findAll(".pl-view-tab")[1].trigger("click");
    expect(wrapper.find("textarea.pl-textarea").exists()).toBe(false);

    // 点 P03 那条：span 9..18 字节（每个汉字 3 字节）应落在下标 3..6
    await wrapper.findAll(".pl-finding-main")[1].trigger("click");
    await flushPromises();

    const restored = wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement;
    expect(restored).toBeTruthy();
    expect(restored.value).toBe(textarea.value);
    expect(restored.selectionStart).toBe(3);
    expect(restored.selectionEnd).toBe(6);
    expect(restored.value.slice(restored.selectionStart, restored.selectionEnd)).toBe("请帮我");
    wrapper.unmount();
  });

  it("shows the diff view only when text changed", async () => {
    applyAllPromptFixes.mockResolvedValue({
      text: "你好，写点东西，尽量简洁\n\n## 输出格式\n【待补充：用什么形式返回？】\n",
      applied: ["T03"],
      changed: true,
      review: reviewPayload({ score: 89, potential: 89 }),
    });
    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    // 没有改动时对比视图是空态文案
    await wrapper.findAll(".pl-view-tab")[2].trigger("click");
    expect(wrapper.find(".pl-diff-empty").exists()).toBe(true);

    await wrapper.findAll(".pl-view-tab")[0].trigger("click");
    await wrapper.findAll(".pl-side-head .btn").at(-1)?.trigger("click");
    await flushPromises();
    expect(applyAllPromptFixes).toHaveBeenCalledWith(TEXT);

    await wrapper.findAll(".pl-view-tab")[2].trigger("click");
    expect(wrapper.findAll(".pl-diff-row").length).toBeGreaterThan(0);
    expect(wrapper.find(".pl-diff-summary").text()).toContain("+");
  });

  it("loads a sample and clears everything back to the empty state", async () => {
    const wrapper = mount(PromptLabView);
    await wrapper.findAll(".vh-actions .btn")[1].trigger("click");
    await wrapper.find(".pl-menu-item").trigger("click");
    await flushPromises();

    expect((wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement).value.length).toBeGreaterThan(20);
    expect(reviewPrompt).toHaveBeenCalledTimes(1);

    await wrapper.findAll(".vh-actions .btn")[2].trigger("click");
    await flushPromises();

    expect((wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement).value).toBe("");
    expect(wrapper.find(".pl-side .empty").exists()).toBe(true);
  });

  it("keeps the previous text on the undo stack", async () => {
    applyPromptFix.mockResolvedValue({
      text: "你好，写点东西，尽量简洁",
      applied: ["P03"],
      changed: true,
      review: reviewPayload({ score: 79 }),
    });
    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    await wrapper.findAll(".pl-finding .btn")[1].trigger("click");
    await flushPromises();

    reviewPrompt.mockClear();
    await wrapper.findAll(".pl-side-head .btn")[0].trigger("click");
    await flushPromises();

    expect((wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement).value).toBe(TEXT);
    // 撤销后要重新体检
    expect(reviewPrompt).toHaveBeenCalledWith(TEXT);
  });

  it("shows the suggestions below the findings, expands on click and copies the body", async () => {
    suggestPromptTips.mockResolvedValue([
      {
        id: "tip:p1",
        source: "tip",
        title: "把输出格式写死",
        summary: "直接说清返回 JSON 与字段名",
        body: "在提示词里写清输出格式：返回 JSON，列出字段名。",
        category: "输出契约",
        topic: "output",
        score: 3.4,
      },
      {
        id: "prompt:x1",
        source: "library",
        title: "我的周报模板",
        summary: "写周报用",
        body: "你是周报助手，返回 JSON。",
        category: "未分类",
        topic: "output",
        score: 1.2,
      },
    ]);
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });

    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    // 体检之后顺带取一次推荐（正在体检的那条不算「可借鉴」，id 传空）
    expect(suggestPromptTips).toHaveBeenCalledWith(TEXT, "");
    expect(wrapper.find(".pl-suggest").exists()).toBe(true);
    // 默认折叠成一行标题：列表项还没渲染
    expect(wrapper.findAll(".pl-suggest-item").length).toBe(0);
    await wrapper.find(".pl-suggest-head").trigger("click");
    expect(wrapper.findAll(".pl-suggest-item").length).toBe(2);
    // 来源徽章 + 主题标签
    expect(wrapper.findAll(".pl-badge").map((b) => b.text())).toEqual([t("promptlab.suggest_tip"), t("promptlab.suggest_library")]);
    expect(wrapper.findAll(".pl-topic").map((b) => b.text())).toEqual([
      t("promptlab.topic.output"),
      t("promptlab.topic.output"),
    ]);
    // 折叠时只有摘要，正文还没渲染
    expect(wrapper.find(".pl-suggest-body").exists()).toBe(false);

    // 点标题展开全文（原样显示）
    await wrapper.findAll(".pl-suggest-title")[0].trigger("click");
    const body = wrapper.find(".pl-suggest-body");
    expect(body.exists()).toBe(true);
    expect(body.element.tagName).toBe("PRE");
    expect(body.text()).toBe("在提示词里写清输出格式：返回 JSON，列出字段名。");

    // 再点一次收起
    await wrapper.findAll(".pl-suggest-title")[0].trigger("click");
    expect(wrapper.find(".pl-suggest-body").exists()).toBe(false);

    // 复制走 clipboard，并提示成功
    await wrapper.findAll(".pl-suggest-item .btn")[0].trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("在提示词里写清输出格式：返回 JSON，列出字段名。");
    expect(toast).toHaveBeenCalledWith(t("promptlab.suggest_copied"), "ok");
  });

  it("leaves no empty block when there is nothing to borrow", async () => {
    // 默认 mock 就返回空
    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);
    expect(wrapper.find(".pl-suggest").exists()).toBe(false);

    // 后端不可用（null）时也静默清空，不弹 toast
    toast.mockReset();
    suggestPromptTips.mockResolvedValue(null);
    await typeInto(wrapper, TEXT + "。");
    expect(wrapper.find(".pl-suggest").exists()).toBe(false);
    expect(toast).not.toHaveBeenCalled();

    // 清空文本时把推荐一起清掉
    suggestPromptTips.mockResolvedValue([
      {
        id: "tip:p1",
        source: "tip",
        title: "把输出格式写死",
        summary: "直接说清返回 JSON 与字段名",
        body: "在提示词里写清输出格式：返回 JSON，列出字段名。",
        category: "输出契约",
        topic: "output",
        score: 3.4,
      },
    ]);
    await typeInto(wrapper, TEXT + "！");
    expect(wrapper.find(".pl-suggest").exists()).toBe(true);

    await wrapper.findAll(".vh-actions .btn")[2].trigger("click");
    await flushPromises();
    expect(wrapper.find(".pl-suggest").exists()).toBe(false);
  });

  /* ---------- 版本保存 / 在途锁 / 过期 occurrence ---------- */

  it("blocks saving a loaded prompt as a new version when nothing changed", async () => {
    listPrompts.mockResolvedValue([
      { id: "p1", title: "Existing", category: "未分类", body: TEXT, tags: [] },
    ]);
    // 保存弹窗是 Teleport 到 body 的；stub 掉才能在 wrapper 里查到。
    const wrapper = mount(PromptLabView, { global: { stubs: { teleport: true } } });

    // 从提示词库载入，内容和原版本一致
    await wrapper.findAll(".vh-actions .btn")[0].trigger("click");
    await flushPromises();
    await wrapper.find(".pl-menu-item").trigger("click");
    await flushPromises();

    await wrapper.find(".pl-actions .btn.save-new-version").trigger("click");
    expect(wrapper.find(".pl-save-modal .btn.primary").attributes("disabled")).toBeDefined();
    expect(wrapper.find(".pl-save-hint").text()).toBe(t("promptlab.save_unchanged"));

    // 填了版本说明就允许另存
    await wrapper.find(".pl-save-modal input").setValue("整理措辞");
    expect(wrapper.find(".pl-save-modal .btn.primary").attributes("disabled")).toBeUndefined();

    // 或者正文有改动也允许另存
    await wrapper.find(".pl-save-modal input").setValue("");
    await wrapper.find("textarea.pl-textarea").setValue(TEXT + "。");
    expect(wrapper.find(".pl-save-modal .btn.primary").attributes("disabled")).toBeUndefined();
  });

  it("applies a fix only once when the adopt button is double-clicked", async () => {
    let resolveFix!: (value: unknown) => void;
    applyPromptFix.mockReturnValue(
      new Promise((resolve) => {
        resolveFix = resolve;
      }),
    );
    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    const button = wrapper.findAll(".pl-finding .btn")[1];
    await button.trigger("click");
    await button.trigger("click");

    expect(applyPromptFix).toHaveBeenCalledTimes(1);
    expect(wrapper.findAll(".pl-finding .btn")[1].attributes("disabled")).toBeDefined();

    resolveFix({
      text: "你好，写点东西，尽量简洁",
      applied: ["P03"],
      changed: true,
      review: reviewPayload({ score: 79 }),
    });
    await flushPromises();

    expect((wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement).value).toBe(
      "你好，写点东西，尽量简洁",
    );
    // 撤销栈只压了一次：撤销一次后按钮就空了
    const undo = wrapper.findAll(".pl-side-head .btn")[0];
    await undo.trigger("click");
    await flushPromises();
    expect((wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement).value).toBe(TEXT);
    expect(wrapper.findAll(".pl-side-head .btn")[0].attributes("disabled")).toBeDefined();
  });

  it("does not apply a fix when the text changed inside the debounce window", async () => {
    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);
    reviewPrompt.mockClear();

    // 防抖还没到点：界面上的 findings 还是旧文本的
    await wrapper.find("textarea.pl-textarea").setValue(TEXT + "！");
    await wrapper.findAll(".pl-finding .btn")[1].trigger("click");
    await flushPromises();

    expect(applyPromptFix).not.toHaveBeenCalled();
    expect(toast).toHaveBeenCalledWith(t("promptlab.review_stale"), "warn");
    // 提示的同时同步重新体检，并取消掉原来那次防抖
    expect(reviewPrompt).toHaveBeenCalledTimes(1);
    expect(reviewPrompt).toHaveBeenCalledWith(TEXT + "！");
  });

  it("keeps newer typing when the text changes while a fix is in flight", async () => {
    let resolveFix!: (value: unknown) => void;
    applyPromptFix.mockReturnValue(
      new Promise((resolve) => {
        resolveFix = resolve;
      }),
    );
    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    await wrapper.findAll(".pl-finding .btn")[1].trigger("click");
    const textarea = wrapper.find("textarea.pl-textarea");
    await textarea.setValue(TEXT + "。");

    resolveFix({
      text: "你好，写点东西，尽量简洁",
      applied: ["P03"],
      changed: true,
      review: reviewPayload({ score: 79 }),
    });
    await flushPromises();

    // 后端结果是旧文本的，不能覆盖用户刚敲的内容
    expect((textarea.element as HTMLTextAreaElement).value).toBe(TEXT + "。");
    expect(toast).toHaveBeenCalledWith(t("promptlab.review_stale"), "warn");
    expect(wrapper.findAll(".pl-side-head .btn")[0].attributes("disabled")).toBeDefined();
  });

  it("cancels the pending debounce when unmounted", async () => {
    const wrapper = mount(PromptLabView);
    await wrapper.find("textarea.pl-textarea").setValue("abc");

    wrapper.unmount();
    vi.advanceTimersByTime(300);
    await flushPromises();

    expect(reviewPrompt).not.toHaveBeenCalled();
  });

  it("keeps the draft and state after leaving and coming back", async () => {
    const first = mount(PromptLabView);
    await typeInto(first, TEXT);
    first.unmount();

    // 重新挂载（相当于切去别的页面再回来）：草稿恢复，并重新体检
    reviewPrompt.mockClear();
    const second = mount(PromptLabView);
    await flushPromises();

    expect((second.find("textarea.pl-textarea").element as HTMLTextAreaElement).value).toBe(TEXT);
    expect(reviewPrompt).toHaveBeenCalledWith(TEXT);
    second.unmount();
  });

  it("removes the draft after 清空 so the next visit is a fresh page", async () => {
    const first = mount(PromptLabView);
    await typeInto(first, TEXT);
    first.unmount();

    const second = mount(PromptLabView);
    await flushPromises();
    await second.find(".btn.ghost").trigger("click");
    await flushPromises();
    expect(localStorage.getItem(PROMPT_LAB_DRAFT_KEY)).toBeNull();
    second.unmount();

    const third = mount(PromptLabView);
    await flushPromises();
    expect((third.find("textarea.pl-textarea").element as HTMLTextAreaElement).value).toBe("");
    third.unmount();
  });
  it("does not overwrite new typing when the template reflow returns late", async () => {
    let resolveReflow!: (value: unknown) => void;
    applyPromptTemplate.mockReturnValue(
      new Promise((resolve) => {
        resolveReflow = resolve;
      }),
    );

    const wrapper = mount(PromptLabView);
    await typeInto(wrapper, TEXT);

    await wrapper.find(".pl-template").trigger("click");
    await wrapper.find("textarea.pl-textarea").setValue(TEXT + "！");

    resolveReflow({
      text: "## 任务\n" + TEXT + "\n",
      applied: ["TEMPLATE"],
      changed: true,
      review: reviewPayload({ score: 92 }),
    });
    await flushPromises();

    // 结果基于旧文本：不能覆盖用户刚输入的内容，也不该进撤销栈。
    expect((wrapper.find("textarea.pl-textarea").element as HTMLTextAreaElement).value).toBe(TEXT + "！");
    expect(toast).toHaveBeenCalledWith(t("promptlab.review_stale"), "warn");
    expect(wrapper.findAll(".pl-side-head .btn")[0].attributes("disabled")).toBeDefined();
  });

  it("does not prefill an old library title when saving a sample", async () => {
    listPrompts.mockResolvedValue([
      {
        id: "p1",
        title: "库里的标题",
        category: "写作",
        tags: ["x"],
        body: "库里的正文内容。",
      },
    ]);

    const wrapper = mount(PromptLabView);
    await flushPromises();
    await wrapper.findAll(".vh-actions .btn")[0].trigger("click");
    await flushPromises();
    await wrapper.find(".pl-menu-item").trigger("click");
    await flushPromises();

    // 载入示例会清掉 loaded，此时「存为提示词」是新建模式。
    await wrapper.findAll(".vh-actions .btn")[1].trigger("click");
    await flushPromises();
    await wrapper.find(".pl-menu-item").trigger("click");
    await flushPromises();

    await wrapper.find(".pl-actions .btn.primary").trigger("click");
    await flushPromises();

    const title = document.body.querySelector<HTMLInputElement>(".pl-save-modal input");
    expect(title?.value).toBe("");
    wrapper.unmount();
  });

  it("clears the version note after saving so the next save is not falsely dirty", async () => {
    listPrompts.mockResolvedValue([
      {
        id: "p1",
        title: "库里的标题",
        category: "写作",
        tags: ["x"],
        body: "库里的正文内容。",
      },
    ]);
    updatePrompt.mockResolvedValue({
      id: "p1",
      title: "库里的标题",
      category: "写作",
      tags: ["x"],
      body: TEXT,
    });

    const wrapper = mount(PromptLabView);
    await flushPromises();
    await wrapper.findAll(".vh-actions .btn")[0].trigger("click");
    await flushPromises();
    await wrapper.find(".pl-menu-item").trigger("click");
    await flushPromises();

    await typeInto(wrapper, TEXT);

    await wrapper.find(".pl-actions .btn.save-new-version").trigger("click");
    await flushPromises();
    const note = document.body.querySelector<HTMLInputElement>(".pl-save-modal input");
    expect(note).not.toBeNull();
    note!.value = "这次改了措辞";
    note!.dispatchEvent(new Event("input"));
    await flushPromises();

    document.body.querySelector<HTMLButtonElement>(".pl-save-modal .btn.primary")!.click();
    await flushPromises();

    expect(updatePrompt).toHaveBeenCalledWith(
      expect.objectContaining({ id: "p1", body: TEXT, note: "这次改了措辞", newVersion: true }),
    );

    // 再打开保存：说明已清空、正文没变，按钮应提示「没有改动」并禁用。
    await wrapper.find(".pl-actions .btn.save-new-version").trigger("click");
    await flushPromises();
    expect(document.body.querySelector<HTMLInputElement>(".pl-save-modal input")?.value).toBe("");
    expect(document.body.querySelector(".pl-save-modal .pl-save-hint")).not.toBeNull();
    expect(document.body.querySelector<HTMLButtonElement>(".pl-save-modal .btn.primary")?.disabled).toBe(true);
    wrapper.unmount();
  });

  it("overwrites the current version from the primary Save button without a dialog", async () => {
    listPrompts.mockResolvedValue([
      { id: "p1", title: "库里的标题", category: "写作", tags: ["x"], body: "库里的正文内容。" },
    ]);
    updatePrompt.mockResolvedValue({
      id: "p1",
      title: "库里的标题",
      category: "写作",
      tags: ["x"],
      body: "优化后的正文。",
    });

    const wrapper = mount(PromptLabView);
    await flushPromises();
    await wrapper.findAll(".vh-actions .btn")[0].trigger("click");
    await flushPromises();
    await wrapper.find(".pl-menu-item").trigger("click");
    await flushPromises();

    // 载入提示词后：主按钮 =「保存」——直接覆盖当前版本，不弹表单、不新增版本。
    await typeInto(wrapper, "优化后的正文。");
    await wrapper.find(".pl-actions .btn.primary").trigger("click");
    await flushPromises();

    expect(document.body.querySelector(".pl-save-modal")).toBeNull();
    expect(updatePrompt).toHaveBeenCalledWith(
      expect.objectContaining({ id: "p1", body: "优化后的正文。", note: "", newVersion: false }),
    );
    expect(toast).toHaveBeenCalledWith(t("promptlab.saved_current"), "ok");

    // 已经存过：再点「保存」不发请求，只提示没有改动。
    await wrapper.find(".pl-actions .btn.primary").trigger("click");
    await flushPromises();
    expect(updatePrompt).toHaveBeenCalledTimes(1);
    expect(toast).toHaveBeenCalledWith(t("promptlab.save_current_unchanged"), "warn");
    wrapper.unmount();
  });

  it("saves the handed-off version by tag instead of the displayed one", async () => {
    // 从提示词库带某个版本交接进来（例如右栏选中的 v1，不是展示版本）
    handOffToPromptLab({
      promptId: "p1",
      tag: "v1",
      title: "旧版标题",
      body: "旧版正文",
      category: "写作",
      tags: ["x"],
    });
    updatePrompt.mockResolvedValue({
      id: "p1",
      title: "旧版标题",
      category: "写作",
      tags: ["x"],
      body: "改过的旧版正文",
      versions: [{ tag: "v1" }],
    });

    const wrapper = mount(PromptLabView);
    await flushPromises();
    await typeInto(wrapper, "改过的旧版正文");
    await wrapper.find(".pl-actions .btn.primary").trigger("click");
    await flushPromises();

    expect(updatePrompt).toHaveBeenCalledWith(
      expect.objectContaining({ id: "p1", tag: "v1", newVersion: false }),
    );
    wrapper.unmount();
  });
});
