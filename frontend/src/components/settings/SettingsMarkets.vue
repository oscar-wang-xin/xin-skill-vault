<script setup lang="ts">
import { inject } from "vue";
import type { SettingsContext } from "./context";
const { marketSources, sourceKindLabel, toggleSource, settings, toggles, flip, save } =
  inject<SettingsContext>("settingsCtx")!;

/** 与后端 config.DefaultRecommendURL 保持一致，仅用于输入框占位提示。 */
const DEFAULT_RECOMMEND_URL = "https://xin-skill-vault-data.pages.dev/xin_skill_collect.json";
/** 与后端 config.DefaultPromptTipsURL 保持一致。 */
const DEFAULT_PROMPT_TIPS_URL = "https://xin-skill-vault-data.pages.dev/xin_prompt_list.json";

/** 清空即回到内置清单；后端把空值当作内置地址处理。 */
const restoreDefaultRecommend = () => {
  settings.recommendUrl = "";
  save("已恢复默认推荐清单");
};

const restoreDefaultTips = () => {
  settings.promptTipsUrl = "";
  save("已恢复默认技巧清单");
};
</script>

<template>
          <h2>市场源</h2>
          <p>支持 skills.sh 兼容协议、静态 index.json 与 GitHub Topic。</p>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text">
                <b>后台自动更新</b>
                <span>启动后在后台刷新市场列表、简介和安装量，不阻塞页面打开。</span>
              </div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: toggles.marketRefresh }"
                  type="button"
                  role="switch"
                  :aria-checked="toggles.marketRefresh"
                  aria-label="后台自动更新市场数据"
                  @click="flip('marketRefresh', '后台市场更新')"
                ></button>
              </div>
            </div>
            <div class="set-row">
              <div class="sr-text">
                <b>更新间隔</b>
                <span>每隔一段时间检查一次市场；默认 30 分钟。</span>
              </div>
              <div class="sr-ctl">
                <select
                  v-model.number="settings.marketRefreshMinutes"
                  class="input market-refresh-select"
                  :disabled="!toggles.marketRefresh"
                  aria-label="市场后台更新间隔"
                  @change="save('已保存 · 市场后台更新间隔')"
                >
                  <option :value="5">5 分钟</option>
                  <option :value="10">10 分钟</option>
                  <option :value="15">15 分钟</option>
                  <option :value="30">30 分钟</option>
                  <option :value="60">1 小时</option>
                  <option :value="120">2 小时</option>
                  <option :value="360">6 小时</option>
                </select>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>推荐清单</h3>
            <div class="set-row">
              <div class="sr-text">
                <b>推荐清单地址</b>
                <span>「资源 → 推荐」每次打开都从这里重新下载 JSON；下载失败时显示上次缓存。留空使用内置清单，填 <code>off</code> 关闭推荐页签。</span>
              </div>
              <div class="sr-ctl sr-ctl-textarea">
                <input
                  v-model="settings.recommendUrl"
                  class="input mono update-lines"
                  type="text"
                  :placeholder="DEFAULT_RECOMMEND_URL"
                  aria-label="推荐清单地址"
                  @change="save('已保存 · 推荐清单地址')"
                />
                <button
                  v-if="settings.recommendUrl"
                  class="btn sm"
                  type="button"
                  data-tip="清空后使用内置的精选清单"
                  @click="restoreDefaultRecommend"
                >恢复默认</button>
              </div>
            </div>
            <div class="set-row">
              <div class="sr-text">
                <b>技巧清单地址</b>
                <span>提示词页「技巧」页签从这里下载 JSON；留空使用内置清单，填 <code>off</code> 关闭技巧页签。</span>
              </div>
              <div class="sr-ctl sr-ctl-textarea">
                <input
                  v-model="settings.promptTipsUrl"
                  class="input mono update-lines"
                  type="text"
                  :placeholder="DEFAULT_PROMPT_TIPS_URL"
                  aria-label="技巧清单地址"
                  @change="save('已保存 · 技巧清单地址')"
                />
                <button
                  v-if="settings.promptTipsUrl"
                  class="btn sm"
                  type="button"
                  data-tip="清空后使用内置的技巧清单"
                  @click="restoreDefaultTips"
                >恢复默认</button>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>来源</h3>
            <div v-for="source in marketSources" :key="source.id" class="set-row">
              <div class="sr-text">
                <b>{{ source.name }}</b>
                <span class="mono path-mono">{{ source.url }}</span>
              </div>
              <div class="sr-ctl">
                <span class="badge outline">{{ sourceKindLabel(source.kind) }}</span>
                <button
                  class="switch"
                  :class="{ on: source.enabled }"
                  type="button"
                  role="switch"
                  :aria-checked="source.enabled"
                  :aria-label="`启用 ${source.name}`"
                  @click="toggleSource(source)"
                ></button>
              </div>
            </div>
          </div>

        
</template>

<style scoped>
.market-refresh-select {
  width: 120px;
}
</style>
