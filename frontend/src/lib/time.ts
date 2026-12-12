/**
 * 后端返回的时间统一是 UTC 的 RFC3339（2026-12-12T08:00:00Z）。
 * 界面按本地时区显示到分钟；直接截字符串会把 UTC 当本地时间，差出时区偏移。
 */
export function localTime(iso: string): string {
  const raw = String(iso || "").trim();
  if (!raw) return "";
  const date = new Date(raw);
  if (Number.isNaN(date.getTime())) {
    // 不是可解析的时间：原样保留日期与时间部分，至少不丢信息。
    return raw.slice(0, 16).replace("T", " ");
  }
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}
