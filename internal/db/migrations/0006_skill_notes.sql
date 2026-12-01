-- 0006：技能抽屉里的个人笔记，按技能 id 持久化。
CREATE TABLE IF NOT EXISTS skill_notes (
  skill_id  TEXT PRIMARY KEY REFERENCES skills(id) ON DELETE CASCADE,
  body      TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
