/** 跨页面数据变更通知；页面/Store 共享同一事件即可刷新各自视图。 */
export const VAULT_CHANGED_EVENT = "xsv:vault-changed";

export type VaultChangeScope = "skills" | "projects" | "all";

export function notifyVaultChanged(scope: VaultChangeScope = "all"): void {
  window.dispatchEvent(new CustomEvent(VAULT_CHANGED_EVENT, { detail: { scope } }));
}

export function onVaultChanged(handler: (scope: VaultChangeScope) => void): () => void {
  const listener = (event: Event) => {
    const custom = event as CustomEvent<{ scope?: VaultChangeScope }>;
    handler(custom.detail?.scope ?? "all");
  };
  window.addEventListener(VAULT_CHANGED_EVENT, listener);
  return () => window.removeEventListener(VAULT_CHANGED_EVENT, listener);
}

/**
 * 合并待刷新的范围。
 *
 * `all` 覆盖其它范围；`skills` 与 `projects` 同时要刷新时也只能落到 `all`
 * （一次全量刷新比两轮各自刷新少一轮 IPC）。
 */
export function mergeVaultScopes(
  pending: VaultChangeScope | null,
  next: VaultChangeScope,
): VaultChangeScope {
  if (pending === null) return next;
  if (pending === "all" || next === "all") return "all";
  return pending === next ? pending : "all";
}

/** 一次变更通知的合并窗口：批量操作会在几十毫秒内连发上百个事件。 */
export const VAULT_CHANGE_DEBOUNCE_MS = 200;

export interface VaultChangeQueue {
  /** 记一次变更，合并窗口结束后才真正回调。 */
  push(scope: VaultChangeScope): void;
  /** 丢弃还没触发的回调（组件卸载、测试收尾）。 */
  cancel(): void;
}

/** 把短时间内的多次变更合并成一次回调，避免批量操作触发 O(N) 次刷新。 */
export function createVaultChangeQueue(
  handler: (scope: VaultChangeScope) => void,
  delay = VAULT_CHANGE_DEBOUNCE_MS,
): VaultChangeQueue {
  let timer: number | undefined;
  let pending: VaultChangeScope | null = null;
  const cancel = () => {
    if (timer !== undefined) window.clearTimeout(timer);
    timer = undefined;
    pending = null;
  };
  return {
    push(scope) {
      pending = mergeVaultScopes(pending, scope);
      if (timer !== undefined) window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        const merged = pending;
        timer = undefined;
        pending = null;
        if (merged) handler(merged);
      }, delay);
    },
    cancel,
  };
}
