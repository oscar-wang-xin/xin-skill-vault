-- 技能依赖：SKILL.md frontmatter 里声明的 requires，存 JSON 数组。
-- 只认显式声明；正文里提到别的技能名通常只是举例，不能当依赖。
ALTER TABLE skills ADD COLUMN requires TEXT;
