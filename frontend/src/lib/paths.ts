/**
 * 固定路径集中在这里，改一处全站生效。
 *
 * 两条线分开，都不提供设置项：
 *   ~/.xin/skills/        只放技能本体，一个技能一个目录
 *   ~/.xin-skill-vault/   应用自己的数据：配置、数据库、缓存、日志、回收站、快照
 *
 * 把数据写进技能目录会让「技能目录」不再是纯粹的可发布内容，
 * 也会让备份与同步把数据库当成技能扫进去，所以硬分开。
 */
export const VAULT_ROOT = "~/.xin/skills";
export const VAULT_ROOT_WIN = "~\\.xin\\skills";

export const APP_DIR = "~/.xin-skill-vault";
export const APP_DIR_WIN = "~\\.xin-skill-vault";

/** 提示词根目录：与技能分开，避免技能扫描把提示词当技能 */
export const PROMPT_ROOT = "~/.xin/prompts";
export const PROMPT_ROOT_WIN = "~\\.xin\\prompts";

export const CONFIG_FILE = `${APP_DIR}/config.json`;
export const DB_FILE = `${APP_DIR}/vault.db`;
export const DB_FILE_WIN = `${APP_DIR_WIN}\\vault.db`;
