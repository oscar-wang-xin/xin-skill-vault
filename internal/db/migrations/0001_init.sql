-- 0001：技能库、Agent、项目、提示词、配置与审计。
-- 文件系统是事实来源；这里的表是可重建的索引与关系。

CREATE TABLE IF NOT EXISTS meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agents (
  id        TEXT PRIMARY KEY,
  name      TEXT NOT NULL,
  short     TEXT,
  color     TEXT,
  icon      TEXT,
  path      TEXT NOT NULL,
  kind      TEXT NOT NULL DEFAULT 'system', -- system / user
  enabled   INTEGER NOT NULL DEFAULT 1,
  detected  INTEGER NOT NULL DEFAULT 0,
  writable  INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS skills (
  id           TEXT PRIMARY KEY,
  slug         TEXT NOT NULL UNIQUE,
  name         TEXT NOT NULL,
  description  TEXT,
  version      TEXT,
  source       TEXT NOT NULL DEFAULT 'manual', -- builtin / market / manual / import
  source_url   TEXT,
  path         TEXT NOT NULL UNIQUE,
  enabled      INTEGER NOT NULL DEFAULT 1,
  content_hash TEXT,
  size_bytes   INTEGER NOT NULL DEFAULT 0,
  file_count   INTEGER NOT NULL DEFAULT 0,
  created_at   TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_skills_slug ON skills(slug);
CREATE INDEX IF NOT EXISTS idx_skills_enabled ON skills(enabled);

CREATE TABLE IF NOT EXISTS skill_agents (
  skill_id     TEXT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
  agent_id     TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
  mode         TEXT NOT NULL DEFAULT 'link', -- link / copy
  target_path  TEXT NOT NULL,
  installed_at TEXT NOT NULL,
  PRIMARY KEY (skill_id, agent_id)
);

CREATE INDEX IF NOT EXISTS idx_skill_agents_agent ON skill_agents(agent_id);

CREATE TABLE IF NOT EXISTS agent_dir_overrides (
  agent_id TEXT PRIMARY KEY,
  patch    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_user_dirs (
  id   TEXT PRIMARY KEY,
  data TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS projects (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  path       TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS project_agents (
  project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  agent_id   TEXT NOT NULL,
  PRIMARY KEY (project_id, agent_id)
);

CREATE TABLE IF NOT EXISTS project_skills (
  project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  skill_id   TEXT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
  mode       TEXT NOT NULL DEFAULT 'link',
  PRIMARY KEY (project_id, skill_id)
);

CREATE TABLE IF NOT EXISTS prompts (
  id         TEXT PRIMARY KEY,
  title      TEXT NOT NULL,
  category   TEXT,
  body       TEXT NOT NULL,
  version    INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_log (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  ts       TEXT NOT NULL,
  kind     TEXT NOT NULL,
  skill_id TEXT,
  agent_id TEXT,
  detail   TEXT
);

CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_log(ts);
