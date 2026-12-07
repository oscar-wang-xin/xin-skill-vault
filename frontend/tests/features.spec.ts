import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";

import { useFeatureStore } from "@/stores/features";

describe("feature visibility flags", () => {
  beforeEach(() => setActivePinia(createPinia()));

  it("allows both optional modules by default", () => {
    const features = useFeatureStore();
    expect(features.disableRecommend).toBe(false);
    expect(features.disablePromptTips).toBe(false);
  });

  it("applies each switch independently", () => {
    const features = useFeatureStore();
    features.apply({ disableRecommend: true, disablePromptTips: false });
    expect(features.disableRecommend).toBe(true);
    expect(features.disablePromptTips).toBe(false);

    features.apply({ disableRecommend: false, disablePromptTips: true });
    expect(features.disableRecommend).toBe(false);
    expect(features.disablePromptTips).toBe(true);
  });
});