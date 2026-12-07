/**
 * 远程地址协议规则：正式环境只接受 HTTPS；HTTP 只放行本机地址，
 * 用于本地清单、测试服务器与开发联调。
 */
export function isSecureRemoteURL(raw: string): boolean {
  try {
    const url = new URL(raw.trim());
    if (!url.host || url.username || url.password) return false;
    if (url.protocol === "https:") return true;
    if (url.protocol !== "http:") return false;
    return url.hostname === "localhost" || url.hostname === "127.0.0.1" || url.hostname === "[::1]" || url.hostname === "::1";
  } catch {
    return false;
  }
}