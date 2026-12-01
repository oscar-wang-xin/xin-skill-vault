CREATE TABLE IF NOT EXISTS skill_tags (
  skill_id TEXT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
  tag      TEXT NOT NULL,
  PRIMARY KEY (skill_id, tag)
);

CREATE INDEX IF NOT EXISTS idx_skill_tags_tag ON skill_tags(tag);
