/**
 * Key-based 文案目录。
 *
 * 约定：
 * - key 使用 `模块.语义` 形式，稳定、可读，不随中文原文变化；
 * - 每条必须同时有 zh 与 en，缺一由测试拦住；
 * - 带变量的条目用 `{name}` 占位，由 t(key, params) 填充。
 *
 * 全部界面模块均已迁移；新增文案按同一格式追加到对应文件。
 */
import { agentsMessages } from "./messages.agents";
import { appMessages } from "./messages.app";
import { commonMessages } from "./messages.common";
import { drawerMessages } from "./messages.drawer";
import { flowMessages } from "./messages.flow";
import { healthMessages } from "./messages.health";
import { libraryMessages } from "./messages.library";
import { marketMessages } from "./messages.market";
import { overviewMessages } from "./messages.overview";
import { paletteMessages } from "./messages.palette";
import { projectsMessages } from "./messages.projects";
import { promptlabMessages } from "./messages.promptlab";
import { promptsMessages } from "./messages.prompts";
import { sessionsMessages } from "./messages.sessions";
import { settingsMessages } from "./messages.settings";
import { uiMessages } from "./messages.ui";
import type { Message } from "./types";

export type { Message };

export const messages = {
  ...agentsMessages,
  ...commonMessages,
  ...drawerMessages,
  ...flowMessages,
  ...healthMessages,
  ...libraryMessages,
  ...marketMessages,
  ...paletteMessages,
  ...projectsMessages,
  ...promptlabMessages,
  ...promptsMessages,
  ...overviewMessages,
  ...appMessages,
  ...sessionsMessages,
  ...settingsMessages,
  ...uiMessages,
} as const satisfies Record<string, Message>;

export type MessageKey = keyof typeof messages;