import type { HelperConfigDTO } from "@/services/vault";

/**
 * 浮窗设置页的「只回写改动字段」。
 *
 * 设置页没有保存按钮，任何改动都即时写回整份 HelperConfigDTO。页面打开后，托盘菜单
 * 或浮窗自己仍可能改 hud.json（enabled / wordHandle / 浮标位置 / lastCollectCategory…），
 * 若拿挂载时的旧快照整份覆盖，会把那些改动抹掉——「明明启用了，浮标却不见了」就是
 * 这么来的。这里把当前表单 h 与「上次与后端同步的快照」做 diff，只挑出本页这次真正
 * 改过的字段，save 时再盖到最新读盘的配置上。
 */
export function helperConfigPatch(
  h: HelperConfigDTO,
  synced: HelperConfigDTO,
): Partial<HelperConfigDTO> {
  const patch: Partial<HelperConfigDTO> = {};
  for (const key of Object.keys(h) as (keyof HelperConfigDTO)[]) {
    if (h[key] !== synced[key]) {
      (patch as Record<string, unknown>)[key] = h[key];
    }
  }
  return patch;
}
