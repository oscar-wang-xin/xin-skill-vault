-- Agent 目录扫描的内容哈希缓存。
--
-- 键是扫描时看到的目录路径，值是目录指纹与内容哈希。
-- 与 skills.dir_fingerprint 同思路：指纹一致就复用哈希，跳过逐文件读取。
-- 这张表只服务于扫描性能，丢了最坏回到全量哈希，不影响任何用户数据。
CREATE TABLE IF NOT EXISTS scan_cache (
  path        TEXT PRIMARY KEY,
  fingerprint TEXT NOT NULL,
  hash        TEXT NOT NULL
);