/**
 * 测试环境统一注入 $t：组件模板里的 key-based 文案在挂载时可用。
 */
import { config } from "@vue/test-utils";

import { t, type MessageKey } from "@/i18n";

config.global.mocks.$t = (key: string, params?: Record<string, string | number>) =>
  t(key as MessageKey, params);