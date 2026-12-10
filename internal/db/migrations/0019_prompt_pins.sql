-- 提示词卡片的置顶：同一时间只有一个提示词置顶，排在列表最前。
-- 这是界面状态，不写进 .md 文件；版本级置顶则存在版本文件的 frontmatter 里。
CREATE TABLE IF NOT EXISTS prompt_pins (
  prompt_id  TEXT PRIMARY KEY,
  created_at TEXT NOT NULL
);
