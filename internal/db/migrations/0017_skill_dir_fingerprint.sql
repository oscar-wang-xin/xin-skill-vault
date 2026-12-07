-- 目录指纹：文件数、总大小、最大修改时间。
--
-- 扫描时先比对指纹；一致就复用 content_hash，跳过逐个文件读取内容。
-- 指纹不参与语义判断，丢失或为空只会让下一次扫描回到全量哈希。
ALTER TABLE skills ADD COLUMN dir_fingerprint TEXT NOT NULL DEFAULT '';