/**
 * 复制到剪贴板。
 *
 * 优先用异步剪贴板 API；不可用或被拒绝时退回 textarea + execCommand，
 * 兼容桌面壳与不支持 Clipboard API 的环境。返回是否成功。
 */
export async function copyText(text: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      return false;
    }
  }
  const ta = document.createElement("textarea");
  ta.value = text;
  document.body.appendChild(ta);
  ta.select();
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch {
    // 抛错时按失败处理，ok 保持 false。
  }
  ta.remove();
  return ok;
}
