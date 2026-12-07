-- 记录技能在上游仓库的定位与提交，用于判断是否有更新。
-- source_path 是技能在仓库里的目录（GitHub commits API 的 path 参数）；
-- source_commit 是安装时该目录最后一次提交的 SHA。
ALTER TABLE skills ADD COLUMN source_repo TEXT;
ALTER TABLE skills ADD COLUMN source_path TEXT;
ALTER TABLE skills ADD COLUMN source_commit TEXT;
