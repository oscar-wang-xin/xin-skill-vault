-- 提示词的效果附件：按提示词 + 版本（tag，如 v3）挂的图片 / 视频 / PDF 等效果样例。
-- 文件本体存在 ~/.xin/prompts-assets/<prompt_id>/ 下，这里只记元数据与备注；
-- 备份 / 恢复不包含这些附件文件。
CREATE TABLE IF NOT EXISTS prompt_assets (
  id         TEXT PRIMARY KEY,
  prompt_id  TEXT NOT NULL,
  tag        TEXT NOT NULL,
  file_name  TEXT NOT NULL,
  stored     TEXT NOT NULL,
  mime       TEXT NOT NULL,
  kind       TEXT NOT NULL,
  size       INTEGER NOT NULL,
  note       TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_prompt_assets_prompt ON prompt_assets(prompt_id, tag);
