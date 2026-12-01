ALTER TABLE prompts ADD COLUMN file_path TEXT;
ALTER TABLE prompts ADD COLUMN current_hash TEXT;

ALTER TABLE prompt_versions ADD COLUMN file_path TEXT;
ALTER TABLE prompt_versions ADD COLUMN hash TEXT;

CREATE INDEX IF NOT EXISTS idx_prompt_versions_file ON prompt_versions(prompt_id, tag);
