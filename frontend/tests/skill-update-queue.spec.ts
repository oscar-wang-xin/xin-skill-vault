import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  enqueueSkillWrite,
  enqueueSkillUpdate,
  isPendingKey,
  isRunningKey,
  queuedSkillKeys,
  skillUpdateQueue,
  skillUpdateQueueSize,
} from "@/lib/skill-update-queue";

/** 一个可以手动放行的任务，用来观察串行行为。 */
function deferredJob(key: string) {
  let release: (ok: boolean) => void = () => {};
  const run = vi.fn(
    () =>
      new Promise<boolean>((resolve) => {
        release = resolve;
      }),
  );
  return { key, name: key, run, release: (ok = true) => release(ok) };
}

async function flush() {
  // 队列在 finally 里用 queueMicrotask 接下一个，多转几轮确保跑完
  for (let i = 0; i < 8; i++) await Promise.resolve();
}

describe("skill update queue", () => {
  beforeEach(async () => {
    // 把上一轮残留的任务放干净
    while (skillUpdateQueue.running || skillUpdateQueueSize()) {
      await flush();
    }
  });

  it("一次只跑一个，第二个点击排队而不是被丢掉", async () => {
    const a = deferredJob("a");
    const b = deferredJob("b");

    expect(enqueueSkillUpdate(a)).toBe(true);
    expect(enqueueSkillUpdate(b)).toBe(true);
    await flush();

    // a 在跑，b 在排队 —— b 的任务还没开始
    expect(isRunningKey("a")).toBe(true);
    expect(isPendingKey("b")).toBe(true);
    expect(b.run).not.toHaveBeenCalled();
    expect(queuedSkillKeys()).toEqual(["a", "b"]);

    a.release(true);
    await flush();

    // a 完成后自动接上 b
    expect(b.run).toHaveBeenCalledTimes(1);
    expect(isRunningKey("b")).toBe(true);
    expect(isPendingKey("b")).toBe(false);

    b.release(true);
    await flush();
    expect(skillUpdateQueue.running).toBe("");
    expect(queuedSkillKeys()).toEqual([]);
  });

  it("同一条重复点击不会重复排队", async () => {
    const a = deferredJob("a");
    enqueueSkillUpdate(a);
    await flush();

    // 正在跑的同 key：拒绝
    expect(enqueueSkillUpdate({ key: "a", name: "a", run: vi.fn() })).toBe(false);

    const b = deferredJob("b");
    enqueueSkillUpdate(b);
    // 已排队的同 key：拒绝
    expect(enqueueSkillUpdate({ key: "b", name: "b", run: vi.fn() })).toBe(false);
    expect(skillUpdateQueue.pending).toEqual(["b"]);

    a.release(true);
    await flush();
    b.release(true);
    await flush();
  });

  it("一个任务失败不影响后面的任务", async () => {
    const a = deferredJob("a");
    const b = deferredJob("b");
    enqueueSkillUpdate(a);
    enqueueSkillUpdate(b);
    await flush();

    a.release(false); // 失败
    await flush();
    expect(b.run).toHaveBeenCalledTimes(1);

    b.release(true);
    await flush();
    expect(skillUpdateQueue.running).toBe("");
  });

  it("任务抛异常也不会卡住队列", async () => {
    const boom = vi.fn().mockRejectedValue(new Error("boom"));
    const after = deferredJob("after");
    enqueueSkillUpdate({ key: "boom", name: "boom", run: boom });
    enqueueSkillUpdate(after);
    await flush();

    expect(after.run).toHaveBeenCalledTimes(1);
    after.release(true);
    await flush();
    expect(skillUpdateQueue.running).toBe("");
  });

  it("更新任务内部再走技能写锁不会自死锁", async () => {
    let innerDone = false;
    enqueueSkillUpdate({
      key: "handraw-style",
      name: "handraw-style",
      run: async () => {
        const result = await enqueueSkillWrite("handraw-style", async () => {
          innerDone = true;
          return "ok";
        });
        expect(result).toBe("ok");
      },
    });
    await flush();

    expect(innerDone).toBe(true);
    expect(skillUpdateQueue.running).toBe("");
  });
});
