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
