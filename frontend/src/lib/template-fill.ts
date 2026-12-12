import { ref } from "vue";

/** 复制前填写模板变量的弹窗状态；同一时间只允许一个。 */
export interface TemplateFillState {
  title: string;
  hint: string;
  vars: string[];
  values: Record<string, string>;
  resolve: (values: Record<string, string> | null) => void;
}

export const templateFillState = ref<TemplateFillState | null>(null);

/**
 * 打开填值弹窗。返回用户填写的值；取消返回 null。
 *
 * 有未处理的请求时先按取消结束，避免两个弹窗叠在一起。
 */
export function fillTemplateAction(title: string, vars: string[], hint = ""): Promise<Record<string, string> | null> {
  if (templateFillState.value) templateFillState.value.resolve(null);
  return new Promise((resolve) => {
    templateFillState.value = {
      title,
      hint,
      vars: [...vars],
      values: Object.fromEntries(vars.map((name) => [name, ""])),
      resolve,
    };
  });
}

export function resolveTemplateFill(values: Record<string, string> | null) {
  const state = templateFillState.value;
  if (!state) return;
  templateFillState.value = null;
  state.resolve(values);
}
