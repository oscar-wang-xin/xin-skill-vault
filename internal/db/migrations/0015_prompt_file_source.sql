-- 提示词改为「文件是唯一数据源」：正文只存在 .md 文件里，
-- 数据库只保留索引（标题、分类、标签、版本号、文件路径、内容哈希）。
-- SQLite 不能直接删列，重建两张表。
CREATE TABLE prompts_new (
  id           TEXT PRIMARY KEY,
  title        TEXT NOT NULL,
  category     TEXT,
  version      INTEGER NOT NULL DEFAULT 1,
  tags         TEXT NOT NULL DEFAULT '[]',
  file_path    TEXT,
  current_hash TEXT,
  created_at   TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);

INSERT INTO prompts_new (id, title, category, version, tags, file_path, current_hash, created_at, updated_at)
SELECT id, title, category, version, COALESCE(tags, '[]'), file_path, current_hash, created_at, updated_at
FROM prompts;

DROP TABLE prompts;
ALTER TABLE prompts_new RENAME TO prompts;

CREATE TABLE prompt_versions_new (
  id         TEXT PRIMARY KEY,
  prompt_id  TEXT NOT NULL REFERENCES prompts(id) ON DELETE CASCADE,
  tag        TEXT NOT NULL,
  title      TEXT NOT NULL,
  category   TEXT,
  tags       TEXT NOT NULL DEFAULT '[]',
  note       TEXT,
  file_path  TEXT,
  hash       TEXT,
  created_at TEXT NOT NULL
);

INSERT INTO prompt_versions_new (id, prompt_id, tag, title, category, tags, note, file_path, hash, created_at)
SELECT id, prompt_id, tag, title, category, COALESCE(tags, '[]'), COALESCE(note, ''), file_path, hash, created_at
FROM prompt_versions;

DROP TABLE prompt_versions;
ALTER TABLE prompt_versions_new RENAME TO prompt_versions;

CREATE INDEX IF NOT EXISTS idx_prompt_versions_prompt ON prompt_versions(prompt_id, created_at);
CREATE INDEX IF NOT EXISTS idx_prompt_versions_file ON prompt_versions(prompt_id, tag);
