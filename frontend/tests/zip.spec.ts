import { describe, expect, it } from "vitest";

import { buildZip } from "@/lib/zip";

const bytesOf = async (blob: Blob) => new Uint8Array(await blob.arrayBuffer());

describe("buildZip", () => {
  it("产出合法的 zip 头尾", async () => {
    const blob = buildZip([{ path: "foo/SKILL.md", content: "# foo" }]);
    const b = await bytesOf(blob);

    // local file header: PK\x03\x04
    expect([...b.slice(0, 4)]).toEqual([0x50, 0x4b, 0x03, 0x04]);
    // EOCD: PK\x05\x06，签名在末尾 22 字节处
    expect([...b.slice(-22, -18)]).toEqual([0x50, 0x4b, 0x05, 0x06]);
  });

  it("文件名与内容按 UTF-8 写入，且不改动内容", async () => {
    const blob = buildZip([{ path: "技能/SKILL.md", content: "你好 zip" }]);
    const text = await blob.text();

    expect(text).toContain("技能/SKILL.md");
    expect(text).toContain("你好 zip");
  });

  it("多条目时中央目录条数与 EOCD 记录一致", async () => {
    const blob = buildZip([
      { path: "a/SKILL.md", content: "A" },
      { path: "b/SKILL.md", content: "B" },
      { path: "c/bundle.json", content: "{}" },
    ]);
    const b = await bytesOf(blob);
    const eocd = b.length - 22;

    // EOCD 偏移 10 是总条目数（小端 2 字节）
    const count = b[eocd + 10] | (b[eocd + 11] << 8);
    expect(count).toBe(3);
  });
});
