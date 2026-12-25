import type { ComputedRef, Ref } from "vue";

import type { MessageKey } from "@/i18n";
import type { Density } from "@/stores/ui";
import type {
  DownloadedUpdate,
  UpdateInfo,
} from "@/services/vault";

export interface SettingsForm {
  language: string;
  startup: string;
  close: string;
  mode: string;
  conflict: string;
  drift: string;
  ignore: string;
  promptRoot: string;
  agentImportMode: "keep" | "link" | "ask";
  updateRepo: string;
  updateMirrors: string;
  updateManifests: string;
  marketRefreshMinutes: number;
  logRetentionDays: number;
  /** 回收站保留天数；0 表示永久保留。 */
  trashRetentionDays: number;
  /** 自动备份的外部目录；留空表示不做自动备份。 */
  backupDir: string;
  /** 外部备份目录里保留的份数，超出的按时间从旧到新清理。 */
  backupKeep: number;
  /** 每天首次启动时自动备份到上面的目录。 */
  autoBackupDaily: boolean;
  recommendUrl: string;
  promptTipsUrl: string;
  disableRecommend: boolean;
  disablePromptTips: boolean;
  /** MCP server 是否允许暴露写工具，默认 false。 */
  mcpAllowWrite: boolean;
}

export interface SettingsToggleState {
  autoUpdate: boolean;
  batchAbort: boolean;
  marketRefresh: boolean;
}

export interface SettingsOption {
  id: string;
  key: MessageKey;
}

/** 设置页子组件共享的父级状态与动作。 */
export interface SettingsContext {
  ui: ReturnType<typeof import("@/stores/ui").useUiStore>;
  vault: ReturnType<typeof import("@/stores/vault").useVault>;
  settings: SettingsForm;
  toggles: SettingsToggleState;
  densityOptions: { id: Density; key: MessageKey }[];
  fontOptions: string[];
  startupOptions: SettingsOption[];
  closeOptions: SettingsOption[];
  shortcuts: { key: MessageKey; keys: string[] }[];
  pickTheme: (id: string) => void;
  /** 主题来源：手动选定，或跟随系统深/浅色。 */
  onThemeMode: (mode: "manual" | "system") => void;
  pickDensity: (id: Density) => void;
  onFontSize: (event: Event) => void;
  onMotion: () => void;
  dialogModeOptions: { id: "modal" | "backdrop"; key: MessageKey; hintKey: MessageKey }[];
  pickDialogMode: (mode: "modal" | "backdrop") => void;
  pickLinkMode: (mode: "junction" | "symlink") => Promise<void>;
  flip: (key: keyof SettingsToggleState, labelKey: MessageKey) => void;
  /** 保存全部设置，返回是否成功；需要「先落盘再继续」的流程据此决定是否往下走。 */
  save: (text?: string) => Promise<boolean>;

  repoPath: string;
  appDir: string;
  dbFile: string;
  trashStats: Ref<{ count: number; bytes: number }>;
  formatBytes: (bytes: number) => string;
  openDir: (which: "skills" | "data" | "prompts") => Promise<void>;
  importBackup: () => Promise<void>;
  exportBackup: () => Promise<void>;
  exportDiagnostics: () => Promise<void>;
  rebuildIndex: () => Promise<void>;
  openTrash: () => Promise<void>;
  emptyTrash: () => Promise<void>;

  APP_META: typeof import("@/lib/app-meta").APP_META;
  brand: string;
  releaseURL: ComputedRef<string>;
  updateNote: ComputedRef<string>;
  hasUpdateSource: ComputedRef<boolean>;
  checking: Ref<boolean>;
  updateInfo: Ref<UpdateInfo | null>;
  downloading: Ref<boolean>;
  downloaded: Ref<DownloadedUpdate | null>;
  checkUpdate: () => Promise<void>;
  downloadUpdate: () => Promise<void>;
  runDownloadedUpdate: () => Promise<void>;
  openGiteeMirror: () => Promise<void>;
  openDonate: () => void;
}
