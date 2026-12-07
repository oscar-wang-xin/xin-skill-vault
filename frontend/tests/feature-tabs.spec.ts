import { createPinia, setActivePinia } from "pinia";
import { shallowMount } from "@vue/test-utils";
import { beforeEach, describe, expect, it } from "vitest";

import MarketView from "@/views/MarketView.vue";
import PromptsView from "@/views/PromptsView.vue";
import { useFeatureStore } from "@/stores/features";

const mountView = () =>
  shallowMount(MarketView, {
    global: { mocks: { $t: (key: string) => key } },
  });

describe("optional resource tabs", () => {
  beforeEach(() => setActivePinia(createPinia()));

  it("shows the recommended tab by default", () => {
    const wrapper = mountView();
    expect(wrapper.findAll("button.res-tab")).toHaveLength(2);
  });

  it("hides the recommended tab when the setting is on", () => {
    const features = useFeatureStore();
    features.apply({ disableRecommend: true, disablePromptTips: false });
    const wrapper = mountView();
    expect(wrapper.findAll("button.res-tab")).toHaveLength(1);
  });

  it("hides the prompt tips tab when the setting is on", () => {
    const features = useFeatureStore();
    features.apply({ disableRecommend: false, disablePromptTips: true });
    const wrapper = shallowMount(PromptsView, {
      global: { mocks: { $t: (key: string) => key } },
    });
    expect(wrapper.findAll("button.prompt-tab")).toHaveLength(1);
  });
});