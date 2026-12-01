<script setup lang="ts">
import { inject } from "vue";
import type { SettingsContext } from "./context";
import AppIcon from "@/components/AppIcon.vue";
const { APP_META, brand, settings, releaseURL, updateNote, hasUpdateSource, checking, updateInfo, downloading, downloaded, checkUpdate, downloadUpdate, runDownloadedUpdate, openGiteeMirror, openDonate, save } = inject<SettingsContext>("settingsCtx")!;
</script>

<template>
          <h2>关于</h2>
          <p>版本、项目与支持作者。</p>

          <div class="about-hero">
            <span class="about-logo" v-html="brand"></span>
            <div class="about-copy">
              <div class="about-name">{{ APP_META.name }}</div>
              <p class="about-tagline">{{ APP_META.tagline }}</p>
              <div class="about-badges">
                <span class="badge accent">v{{ APP_META.version }}</span>
                <span class="badge outline">{{ APP_META.license }}</span>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>版本</h3>
            <div class="set-row">
              <div class="sr-text"><b>当前版本</b><span>v{{ APP_META.version }}</span></div>
              <div class="sr-ctl">
                <a v-if="releaseURL" class="btn sm about-link" :href="releaseURL" target="_blank" rel="noreferrer" data-tip="查看历史版本与更新说明">
                  <AppIcon name="external" :size="13" /> 更新日志
                </a>
              </div>
            </div>
            <div class="set-row">
              <div class="sr-text">
                <b>更新仓库</b>
                <span>填写 GitHub 的 owner/repo；留空则使用构建时配置</span>
              </div>
              <div class="sr-ctl">
                <input
                  v-model="settings.updateRepo"
                  class="input mono update-repo"
                  placeholder="owner/repo"
                  aria-label="更新仓库"
                  @change="save('已保存 · 更新仓库')"
                />
              </div>
            </div>
            <div class="set-row">
              <div class="sr-text">
                <b>GitHub 加速前缀</b>
                <span>每行一个；会自动拼在 GitHub API 前面，例如 https://ghfast.top/</span>
              </div>
              <div class="sr-ctl sr-ctl-textarea">
                <textarea v-model="settings.updateMirrors" class="input mono update-lines" rows="3" placeholder="https://ghfast.top/" @change="save('已保存 · GitHub 加速前缀')"></textarea>
              </div>
            </div>
            <div class="set-row">
              <div class="sr-text">
                <b>自定义更新清单</b>
                <span>每行一个 JSON 地址；国内可放 Gitee / 自己的服务器</span>
              </div>
              <div class="sr-ctl sr-ctl-textarea">
                <textarea v-model="settings.updateManifests" class="input mono update-lines" rows="3" placeholder="https://example.com/xin-skill-vault-update.json" @change="save('已保存 · 自定义更新清单')"></textarea>
              </div>
            </div>
            <div class="set-row">
              <div class="sr-text">
                <b>检查更新</b>
                <span>{{ updateNote }}</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :disabled="checking || !hasUpdateSource" :data-tip="hasUpdateSource ? '按顺序检查更新源' : '先填写更新仓库、加速前缀或自定义清单'" @click="checkUpdate">
                  <span v-if="checking" class="about-spin"><AppIcon name="refresh" :size="13" /></span>
                  <AppIcon v-else name="download" :size="13" />
                  {{ checking ? "检查中…" : "检查更新" }}
                </button>
                <button class="btn sm" type="button" data-tip="用系统默认浏览器打开 Gitee 国内镜像" @click="openGiteeMirror">
                  <AppIcon name="external" :size="13" /> Gitee 镜像
                </button>
              </div>
            </div>
            <div v-if="updateInfo?.hasUpdate" class="set-row">
              <div class="sr-text">
                <b>更新包</b>
                <span v-if="updateInfo.downloadUrl">已找到 {{ updateInfo.assetName || "安装包" }}，可下载后运行</span>
                <span v-else>当前更新源没有提供直接安装包，请打开 Release 页面手动下载</span>
              </div>
              <div class="sr-ctl">
                <button v-if="updateInfo.downloadUrl" class="btn sm" type="button" :disabled="downloading" data-tip="下载 Windows 安装包" @click="downloadUpdate">
                  <span v-if="downloading" class="about-spin"><AppIcon name="refresh" :size="13" /></span>
                  <AppIcon v-else name="download" :size="13" />
                  {{ downloading ? "下载中…" : "下载更新" }}
                </button>
                <button v-if="downloaded" class="btn sm" type="button" data-tip="运行已下载的安装包" @click="runDownloadedUpdate">
                  <AppIcon name="play" :size="13" /> 运行安装包
                </button>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>支持</h3>
            <div class="set-row">
              <div class="sr-text"><b>打赏</b><span>如果这个工具帮到了你，可以请作者喝杯咖啡</span></div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" data-tip="打开微信支付二维码" @click="openDonate">
                  <AppIcon name="heart" :size="13" /> 打赏
                </button>
              </div>
            </div>
          </div>
        
</template>
