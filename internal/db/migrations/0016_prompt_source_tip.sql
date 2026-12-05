-- 记录提示词来自哪条远程技巧，用于「技巧」页标记「已加入」。
--
-- 只存索引：正文仍只存在 .md 文件里，这里仅保存来源条目标识。
-- 来源不参与正文语义，丢了也只是把条目显示成「未加入」，可再次加入时去重。
ALTER TABLE prompts ADD COLUMN source_tip_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_prompts_source_tip ON prompts(source_tip_id);
