import { describe, expect, it } from "vitest";

import { findingSlug } from "@/lib/finding";

describe("finding slug", () => {
  it("uses the backend slug instead of the display path", () => {
    expect(findingSlug({ slug: "archive", path: "C:/skills/archive", name: "Archive" })).toBe("archive");
  });

  it("falls back to the path leaf for sample data", () => {
    expect(findingSlug({ path: "skills/diagram-design", name: "Diagram" })).toBe("diagram-design");
  });
});
