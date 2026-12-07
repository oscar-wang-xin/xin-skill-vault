CREATE TABLE IF NOT EXISTS project_distributions (
  project_id   TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  skill_id     TEXT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
  agent_id     TEXT NOT NULL,
  target_path  TEXT NOT NULL,
  mode         TEXT NOT NULL DEFAULT 'link',
  installed_at TEXT NOT NULL,
  PRIMARY KEY (project_id, skill_id, agent_id)
);

CREATE INDEX IF NOT EXISTS idx_project_dist_project ON project_distributions(project_id);
