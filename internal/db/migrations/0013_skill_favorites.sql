CREATE TABLE IF NOT EXISTS skill_favorites (
  skill_id   TEXT PRIMARY KEY REFERENCES skills(id) ON DELETE CASCADE,
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_skill_favorites_created ON skill_favorites(created_at);
