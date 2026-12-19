/**
 * 本地模型探测与选择（提示词优化的 L2）。
 *
 * Prompt Lab 顶栏与设置页共用同一份探测结果结构：归一 provider、过滤没有模型的
 * provider、按 localStorage 里记住的选择回落。探测本身不进缓存，每次进来都重探。
 */
import { computed, ref } from "vue";

import { joinModelChoice, modelChoice, resolveModelChoice, setModelChoice } from "@/lib/local-model";
import { localModelStatus, type LocalModelStatusDTO } from "@/services/vault";

export function useLocalModels() {
  /** 探测结果：null = 还没探过（或后端不可用）。 */
  const status = ref<LocalModelStatusDTO | null>(null);

  /** 探到的 provider（只留真有模型的；models 归一成数组，后端给的是 Go 切片）。 */
  const providers = computed(() =>
    (status.value?.providers ?? [])
      .map((provider) => ({
        id: provider.id,
        name: provider.name,
        baseUrl: provider.baseUrl,
        models: provider.models ?? [],
      }))
      .filter((provider) => provider.models.length > 0),
  );
  const available = computed(() => status.value?.available === true);
  /** 当前真正会用到的 provider + 模型（选过的掉线了就回落到第一个）。 */
  const activeModel = computed(() => resolveModelChoice(providers.value, modelChoice.value));

  /** 探一次；选过的模型还在就继续用，掉线了就回落到第一个并把它记下来。 */
  async function detect(): Promise<LocalModelStatusDTO | null> {
    const next = await localModelStatus();
    status.value = next;
    if (next) {
      const resolved = resolveModelChoice(next.providers ?? [], modelChoice.value);
      if (resolved.providerId) setModelChoice(joinModelChoice(resolved.providerId, resolved.model));
    }
    return next;
  }

  return { status, providers, available, activeModel, detect };
}
