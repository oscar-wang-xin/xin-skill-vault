-- skills.slug 已有唯一索引（sqlite_autoindex_skills_1），
-- 这条普通索引只是让每次写入多维护一份，查询用不上。
DROP INDEX IF EXISTS idx_skills_slug;
