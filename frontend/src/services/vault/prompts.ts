/**
 * 提示词：卡片增删改、版本置顶、Prompt Lab 体检与修复、技巧清单、分类与导入导出。
 */
import type {
  AddPromptAssetRequest,
  AddPromptTipRequest,
  BatchUpdatePromptsRequest,
  BatchUpdatePromptsResult,
  BuiltinSkillStatusDTO,
  CreatePromptRequest,
  DeletePromptVersionRequest,
  ExportPromptsResult,
  ImportPromptsResult,
  PromptInboxStatusDTO,
  PinPromptRequest,
  PinPromptVersionRequest,
  PromptAssetDTO,
  PromptCategoryDTO,
  PromptCategoryRequest,
  PromptDTO,
  PromptLabReviewDTO,
  PromptLabRewriteDTO,
  PromptLabSuggestionDTO,
  PromptScoreDTO,
  PromptTipFeedDTO,
  UpdatePromptAssetNoteRequest,
  UpdatePromptRequest,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { captureServiceError } from "./shared";

export async function listPrompts(): Promise<PromptDTO[] | null> {
  try {
    return await VaultService.ListPrompts();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function createPrompt(req: CreatePromptRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.CreatePrompt(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function updatePrompt(req: UpdatePromptRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.UpdatePrompt(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 设置或取消某个版本的置顶；置顶版本是卡片默认展示内容。 */
export async function pinPromptVersion(req: PinPromptVersionRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.PinPromptVersion(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 设置或取消提示词卡片的置顶；同一时间只有一个。 */
export async function pinPrompt(req: PinPromptRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.PinPrompt(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function deletePrompt(id: string): Promise<boolean> {
  try {
    await VaultService.DeletePrompt(id);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

export async function deletePromptVersion(req: DeletePromptVersionRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.DeletePromptVersion(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/**
 * 体检一段提示词（Prompt Lab）。
 *
 * 后端是纯规则引擎：不联网、不调模型、不写磁盘，同样的输入永远同样的分数。
 * 后端不可用（浏览器预览）时返回 null，页面走空态。
 */
export async function reviewPrompt(text: string): Promise<PromptLabReviewDTO | null> {
  try {
    return await VaultService.ReviewPrompt(text);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 采纳某一条 finding：后端在当前文本上重新体检，再应用该 rule 的第 occurrence 条改动。 */
export async function applyPromptFix(
  text: string,
  rule: string,
  occurrence: number,
): Promise<PromptLabRewriteDTO | null> {
  try {
    return await VaultService.ApplyPromptFix(text, rule, occurrence);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 应用全部安全自动修（不改写作者原话，插入的占位带【待补充：…】）。 */
export async function applyAllPromptFixes(text: string): Promise<PromptLabRewriteDTO | null> {
  try {
    return await VaultService.ApplyAllPromptFixes(text);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 从技巧清单缓存 + 我的提示词库里找至多 3 条「可借鉴」；后端不可用时返回 null。 */
export async function suggestPromptTips(
  text: string,
  excludePromptId: string,
): Promise<PromptLabSuggestionDTO[] | null> {
  try {
    return await VaultService.SuggestPromptTips(text, excludePromptId);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 把没有分节的提示词按模板重排：只搬原句、补小节标题，不改写内容。 */
export async function applyPromptTemplate(text: string): Promise<PromptLabRewriteDTO | null> {
  try {
    return await VaultService.ApplyPromptTemplate(text);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 提示词库里每条的体检分数（后端按正文哈希缓存）；后端不可用时返回 null。 */
export async function listPromptScores(): Promise<PromptScoreDTO[] | null> {
  try {
    return await VaultService.ListPromptScores();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/**
 * 侧栏角标用的提示词条数。
 *
 * 走 CountPrompts：只数提示词目录里的 id（按 id 去重），不读正文、同步索引，
 * 也不让 Prompt Lab 的语料缓存失效。以前这里用 ListPromptScores 顶过，
 * 那条路后端照样跑一遍 ListPrompts——扫盘 + 索引同步 + 缓存失效一样不少。
 */
export async function listPromptCount(): Promise<number | null> {
  try {
    return await VaultService.CountPrompts();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function listPromptCategories(): Promise<PromptCategoryDTO[] | null> {
  try { return await VaultService.ListPromptCategories(); } catch (error) { captureServiceError(error); return null; }
}
/** 提示词技巧清单：每次都以线上为准，失败时回退缓存。 */
export async function getPromptTips(refresh = false): Promise<PromptTipFeedDTO | null> {
  try {
    return await VaultService.GetPromptTips({ sourceUrl: "", query: "", limit: 0, refresh });
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 把一条技巧加进「我的提示词」；分类不存在时后端会自动创建。 */
export async function addPromptTip(req: AddPromptTipRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.AddPromptTip(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function createPromptCategory(name: string): Promise<PromptCategoryDTO[] | null> {
  try { return await VaultService.CreatePromptCategory(name); } catch (error) { captureServiceError(error); return null; }
}
export async function renamePromptCategory(request: PromptCategoryRequest): Promise<PromptCategoryDTO[] | null> {
  try { return await VaultService.RenamePromptCategory(request); } catch (error) { captureServiceError(error); return null; }
}
export async function deletePromptCategory(name: string): Promise<PromptCategoryDTO[] | null> {
  try { return await VaultService.DeletePromptCategory(name); } catch (error) { captureServiceError(error); return null; }
}

/** 导出提示词到目录；返回导出的版本文件数，失败/取消返回 null。 */
export async function exportPrompts(req: { dir: string; id?: string; category?: string }): Promise<ExportPromptsResult | null> {
  try {
    return await VaultService.ExportPrompts(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 从目录导入提示词。 */
export async function importPrompts(dir: string): Promise<ImportPromptsResult | null> {
  try {
    return await VaultService.ImportPrompts({ dir });
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 默认提示词目录的绝对路径；后端不可用时返回空串。 */
export async function defaultPromptRoot(): Promise<string> {
  try { return await VaultService.DefaultPromptRoot(); } catch (error) { captureServiceError(error); return ""; }
}

/** 收件箱里待导入的条数；后端不可用时返回 null。 */
export async function promptInboxStatus(): Promise<PromptInboxStatusDTO | null> {
  try { return await VaultService.GetPromptInboxStatus(); } catch (error) { captureServiceError(error); return null; }
}

/** 一次性导入收件箱里的全部提示词；失败返回 null。 */
export async function importPromptInbox(): Promise<ImportPromptsResult | null> {
  try { return await VaultService.ImportPromptInbox(); } catch (error) { captureServiceError(error); return null; }
}

/** 在文件管理器里打开收件箱（不存在则先创建）。 */
export async function openPromptInboxDir(): Promise<boolean> {
  try { await VaultService.OpenPromptInboxDir(); return true; } catch (error) { captureServiceError(error); return false; }
}

/** 内置配套技能是否已装进技能库；后端不可用时返回 null。 */
export async function promptInboxSkillStatus(): Promise<BuiltinSkillStatusDTO | null> {
  try { return await VaultService.GetPromptInboxSkillStatus(); } catch (error) { captureServiceError(error); return null; }
}

/** 把内置配套技能装进技能库；失败返回 null。 */
export async function installPromptInboxSkill(): Promise<BuiltinSkillStatusDTO | null> {
  try { return await VaultService.InstallPromptInboxSkill(); } catch (error) { captureServiceError(error); return null; }
}

/** 批量修改选中提示词的分类 / 标签；失败返回 null。 */
export async function batchUpdatePrompts(
  req: BatchUpdatePromptsRequest,
): Promise<BatchUpdatePromptsResult | null> {
  try { return await VaultService.BatchUpdatePrompts(req); } catch (error) { captureServiceError(error); return null; }
}

/* ---------- 效果附件：提示词（按版本）的图片 / 视频 / PDF 等效果样例 ---------- */

/** 列出某条提示词的全部效果附件（所有版本）。后端不可用时返回 null。 */
export async function listPromptAssets(promptId: string): Promise<PromptAssetDTO[] | null> {
  try {
    return await VaultService.ListPromptAssets(promptId);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 新增一条效果附件（文件内容以 base64 传）。失败返回 null。 */
export async function addPromptAsset(req: AddPromptAssetRequest): Promise<PromptAssetDTO | null> {
  try {
    return await VaultService.AddPromptAsset(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 改某条效果附件的备注；失败返回 false。 */
export async function updatePromptAssetNote(req: UpdatePromptAssetNoteRequest): Promise<boolean> {
  try {
    await VaultService.UpdatePromptAssetNote(req);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 删除一条效果附件；失败返回 false。 */
export async function deletePromptAsset(id: string): Promise<boolean> {
  try {
    await VaultService.DeletePromptAsset(id);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 用系统默认程序打开效果附件原件（视频 / PDF / 其他格式的兜底）。 */
export async function openPromptAsset(id: string): Promise<boolean> {
  try {
    await VaultService.OpenPromptAsset(id);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 效果附件的资源地址：原件走 /__prompt-assets/<id>，图片缩略图加 ?thumb=1。 */
export function promptAssetURL(id: string, thumb = false): string {
  return `/__prompt-assets/${encodeURIComponent(id)}${thumb ? "?thumb=1" : ""}`;
}
