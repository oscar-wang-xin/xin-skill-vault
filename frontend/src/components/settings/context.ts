import type { ComputedRef, Ref } from "vue";

import type { MarketSource } from "@/lib/types";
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
  recommendUrl: string;
  promptTipsUrl: string;
}

export interface SettingsToggleState {
  autoUpdate: boolean;
  batchAbort: boolean;
  marketRefresh: boolean;
}

export interface SettingsOption {
  id: string;
  label: string;
}

/** 设置页子组件共享的父级状态与动作。 */
export interface SettingsContext {
  ui: ReturnType<typeof import("@/stores/ui").useUiStore>;
  vault: ReturnType<typeof import("@/stores/vault").useVault>;
  settings: SettingsForm;
  toggles: SettingsToggleState;
  marketSources: Ref<MarketSource[]>;

  densityOptions: { id: Density; label: string }[];
  fontOptions: string[];
  startupOptions: SettingsOption[];
  closeOptions: SettingsOption[];
  shortcuts: { action: string; keys: string[] }[];
  pickTheme: (id: string, name: string) => void;
  pickDensity: (id: Density) => void;
  onFontSize: (event: Event) => void;
  onMotion: () => void;
  dialogModeOptions: { id: "modal" | "backdrop"; label: string; hint: string }[];
  pickDialogMode: (mode: "modal" | "backdrop") => void;
  pickLinkMode: (mode: "junction" | "symlink") => Promise<void>;
  flip: (key: keyof SettingsToggleState, label: string) => void;
  save: (text?: string) => Promise<void>;

  sourceKindLabel: (kind: string) => string;
  toggleSource: (source: MarketSource) => Promise<void>;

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
