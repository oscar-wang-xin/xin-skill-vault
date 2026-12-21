/**
 * 把「整份状态写回」串成一条链。
 *
 * 连续改设置会并发发出多份「整份配置」写，完成顺序不保证，旧快照后落盘就会盖掉新状态。
 * 这里让正在写的时候后来的调用只记下最后一份文案（Label），等这一份写完再补写一次——
 * 补写时取的是调用方当时的最新状态，不是旧快照。
 */
export interface SerializedSave<Label> {
  /**
   * 提交一次写回。
   *
   * 正在写时不会另开一次，而是记下文案并等当前这条链跑完（含补写）再返回，
   * 所以返回值始终是「含自己这次改动」的成败。
   */
  run(label: Label): Promise<boolean>;
  /** 是否正在写（调试与测试用；不影响调用方的 await 语义）。 */
  busy(): boolean;
}

export function createSerializedSave<Label>(
  write: (label: Label) => Promise<boolean>,
): SerializedSave<Label> {
  let inFlight: Promise<boolean> | null = null;
  let queued: Label | null = null;

  const run = (label: Label): Promise<boolean> => {
    if (inFlight) {
      queued = label;
      return inFlight;
    }
    const task = (async (): Promise<boolean> => {
      let current = label;
      let ok = await write(current);
      // 期间又来过的调用：只补写最后一次，且每次都用调用方的最新状态。
      while (queued !== null) {
        current = queued;
        queued = null;
        ok = await write(current);
      }
      return ok;
    })();
    inFlight = task;
    const clear = () => {
      if (inFlight === task) inFlight = null;
      // 异常路径也清：否则上一轮的旧 label 会留给下一次 run() 多写一遍。
      queued = null;
    };
    void task.then(clear, clear);
    return task;
  };

  return { run, busy: () => inFlight !== null };
}
