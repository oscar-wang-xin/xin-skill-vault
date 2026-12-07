-- 0005：项目内一个技能可以只分发给部分 Agent。
CREATE TABLE IF NOT EXISTS project_skill_agents (
  project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  skill_id   TEXT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
  agent_id   TEXT NOT NULL,
  PRIMARY KEY (project_id, skill_id, agent_id)
);

CREATE INDEX IF NOT EXISTS idx_project_skill_agents_skill ON project_skill_agents(skill_id);
