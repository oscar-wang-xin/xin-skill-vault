import { computed, ref } from "vue";
import { describe, expect, it } from "vitest";

import { useAgentEntryList } from "@/lib/agent-entry-list";
import type { AgentDirEntry } from "@/services/vault";

const makeEntry = (patch: Partial<AgentDirEntry> & { id: string; name: string }): AgentDirEntry =>
  ({
    slug: patch.name.toLowerCase(),
    path: `C:/agents/${patch.name}`,
    detail: "",
    managed: false,
    linked: false,
    status: "unmanaged",
    sizeBytes: 0,
    disabled: false,
    ...patch,
  }) as AgentDirEntry;

const entries: AgentDirEntry[] = [
  makeEntry({ id: "1", name: "alpha", managed: true, linked: true, status: "linked", sizeBytes: 300 }),
  makeEntry({ id: "2", name: "beta", managed: false, linked: false, status: "unmanaged", sizeBytes: 100 }),
  makeEntry({ id: "3", name: "gamma", managed: false, linked: false, status: "invalid", sizeBytes: 200 }),
];

function setup(checked: string[] = []) {
  const list = ref(entries);
  const ids = ref(checked);
  const api = useAgentEntryList({
    entries: computed(() => list.value),
    isChecked: (id) => ids.value.includes(id),
  });
  return { api, ids, list };
}

describe("useAgentEntryList", () => {
  it("filters by vault status", () => {
    const { api } = setup();
    api.vaultFilter.value = "managed";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["1"]);
    api.vaultFilter.value = "unmanaged";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["2", "3"]);
    api.clearEntryFilters();
    expect(api.visibleDirectoryEntries.value).toHaveLength(3);
  });

  it("filters by link status, treating invalid links separately", () => {
    const { api } = setup();
    api.linkFilter.value = "linked";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["1"]);
    api.linkFilter.value = "unlinked";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["2"]);
    api.linkFilter.value = "invalid";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["3"]);
  });

  it("matches name, slug, path and status labels", () => {
    const { api } = setup();
    api.entryQuery.value = "GAMMA";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["3"]);
    api.entryQuery.value = "无效链接";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["3"]);
    api.entryQuery.value = "alpha";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["1"]);
  });

  it("sorts by the selected field in both directions", () => {
    const { api } = setup();
    api.entrySortBy.value = "size";
    api.entrySortDir.value = "asc";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["2", "3", "1"]);
    api.toggleEntrySortDir();
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["1", "3", "2"]);

    api.entrySortBy.value = "name";
    api.entrySortDir.value = "asc";
    expect(api.visibleDirectoryEntries.value.map((e) => e.id)).toEqual(["1", "2", "3"]);
  });

  it("reports all / some selected for the visible rows", () => {
    const { api, ids } = setup(["1"]);
    expect(api.allVisibleSelected.value).toBe(false);
    expect(api.someVisibleSelected.value).toBe(true);
    ids.value = ["1", "2", "3"];
    expect(api.allVisibleSelected.value).toBe(true);
    expect(api.someVisibleSelected.value).toBe(false);
    api.vaultFilter.value = "managed";
    ids.value = [];
    expect(api.allVisibleSelected.value).toBe(false);
    expect(api.someVisibleSelected.value).toBe(false);
  });

  it("counts active filters", () => {
    const { api } = setup();
    expect(api.entryFilterCount.value).toBe(0);
    api.setVaultFilter("managed");
    api.setLinkFilter("invalid");
    expect(api.entryFilterCount.value).toBe(2);
    api.clearEntryFilters();
    expect(api.entryFilterCount.value).toBe(0);
  });
});