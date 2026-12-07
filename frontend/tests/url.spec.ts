import { describe, expect, it } from "vitest";

import { isSecureRemoteURL } from "@/lib/url";

describe("remote URL policy", () => {
  it("accepts HTTPS", () => {
    expect(isSecureRemoteURL("https://github.com/owner/repo")).toBe(true);
  });

  it("accepts HTTP only for local development", () => {
    expect(isSecureRemoteURL("http://localhost:8767/feed.json")).toBe(true);
    expect(isSecureRemoteURL("http://127.0.0.1:8767/feed.json")).toBe(true);
    expect(isSecureRemoteURL("http://[::1]:8767/feed.json")).toBe(true);
    expect(isSecureRemoteURL("http://example.com/feed.json")).toBe(false);
  });

  it("rejects unsupported schemes, credentials and malformed input", () => {
    expect(isSecureRemoteURL("ftp://example.com/file.zip")).toBe(false);
    expect(isSecureRemoteURL("https://user:pass@example.com/file.zip")).toBe(false);
    expect(isSecureRemoteURL("not a url")).toBe(false);
  });
});