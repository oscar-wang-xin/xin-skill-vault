CREATE TABLE IF NOT EXISTS skill_groups (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  color TEXT NOT NULL DEFAULT '#64748B',
  icon TEXT NOT NULL DEFAULT 'layers',
  preset INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS skill_group_skills (
  group_id TEXT NOT NULL REFERENCES skill_groups(id) ON DELETE CASCADE,
  skill_id TEXT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
  PRIMARY KEY (group_id, skill_id)
);

CREATE TABLE IF NOT EXISTS skill_group_agents (
  group_id TEXT NOT NULL REFERENCES skill_groups(id) ON DELETE CASCADE,
  agent_id TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
  PRIMARY KEY (group_id, agent_id)
);

CREATE INDEX IF NOT EXISTS idx_skill_group_skills_skill ON skill_group_skills(skill_id);
CREATE INDEX IF NOT EXISTS idx_skill_group_agents_agent ON skill_group_agents(agent_id);
