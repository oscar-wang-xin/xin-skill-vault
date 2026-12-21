<script setup lang="ts">

import { inject, ref } from "vue";
import type { SettingsContext } from "./context";
import AppIcon from "@/components/AppIcon.vue";
import HelpModal from "@/components/HelpModal.vue";
import { openExternalWithToast } from "@/lib/external-link";
import { useUiStore } from "@/stores/ui";
const { APP_META, brand, releaseURL, updateNote, hasUpdateSource, checking, updateInfo, downloading, downloaded, checkUpdate, downloadUpdate, runDownloadedUpdate, openGiteeMirror, openDonate } = inject<SettingsContext>("settingsCtx")!

/** 使用帮助面板开关（只有这个页面用，不必进 SettingsContext）。 */
const helpOpen = ref(false);;

const ui = useUiStore();

/** 更新日志：走统一的外链校验（只放行 https）并在被拦/打不开时给 toast。 */
const openReleaseLog = async () => {
  const url = releaseURL.value;
  if (!url) return;
  await openExternalWithToast(url, (text, tone) => ui.toast(text, tone ?? "warn"));
};
</script>

<template>
          <h2>{{ $t("settings.about") }}</h2>
          <p>{{ $t("settings.version_project_and_supporting_author") }}</p>

          <div class="about-hero">
            <span class="about-logo" v-html="brand"></span>
            <div class="about-copy">
              <div class="about-name">{{ APP_META.name }}</div>
              <p class="about-tagline">{{ $t("settings.tagline") }}</p>
              <div class="about-badges">
                <span class="badge accent">v{{ APP_META.version }}</span>
                <span class="badge outline">{{ APP_META.license }}</span>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>{{ $t("settings.version") }}</h3>
            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.current_version") }}</b><span>v{{ APP_META.version }}</span></div>
              <div class="sr-ctl">
                <button v-if="releaseURL" class="btn sm about-link" type="button" :data-tip="$t('settings.view_version_history_and_update_notes')" @click="openReleaseLog">
                  <AppIcon name="external" :size="13" /> {{ $t("settings.update_log") }}
                </button>
                <button class="btn sm" type="button" :data-tip="$t('help.open_tip')" @click="helpOpen = true">
                  <AppIcon name="file" :size="13" /> {{ $t("help.open") }}
                </button>
              </div>
            </div>
            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.check_for_updates") }}</b>
                <span>{{ updateNote }}</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :disabled="checking || !hasUpdateSource" :data-tip="$t('settings.check_for_a_new_version')" @click="checkUpdate">
                  <span v-if="checking" class="about-spin"><AppIcon name="refresh" :size="13" /></span>
                  <AppIcon v-else name="download" :size="13" />
                  {{ checking ? $t("settings.checking") : $t("settings.check_updates") }}
                </button>
                <button class="btn sm" type="button" :data-tip="$t('settings.open_the_gitee_domestic_image_with_the_system_default_browser')" @click="openGiteeMirror">
                  <AppIcon name="external" :size="13" /> {{ $t("settings.gitee_image") }}
                </button>
              </div>
            </div>
            <div v-if="updateInfo?.hasUpdate" class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.update_package") }}</b>
                <span v-if="updateInfo.downloadUrl">{{ $t("settings.found_package", { name: updateInfo.assetName || $t("settings.installer_package") }) }}</span>
                <span v-else>{{ $t("settings.the_current_update_source_does_not_provide_a_direct_installation") }}</span>
              </div>
              <div class="sr-ctl">
                <button v-if="updateInfo.downloadUrl" class="btn sm" type="button" :disabled="downloading" :data-tip="$t('settings.download_the_windows_installation_package')" @click="downloadUpdate">
                  <span v-if="downloading" class="about-spin"><AppIcon name="refresh" :size="13" /></span>
                  <AppIcon v-else name="download" :size="13" />
                  {{ downloading ? $t("settings.downloading") : $t("settings.download_update") }}
                </button>
                <button v-if="downloaded" class="btn sm" type="button" :data-tip="$t('settings.run_the_downloaded_installation_package')" @click="runDownloadedUpdate">
                  <AppIcon name="play" :size="13" /> {{ $t("settings.run_the_installation_package") }}
                </button>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>{{ $t("settings.support") }}</h3>
            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.reward") }}</b><span>{{ $t("settings.if_this_tool_helps_you_you_can_ask_the_author_for_a_cup_of_coffe") }}</span></div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :data-tip="$t('settings.open_wechat_pay_qr_code')" @click="openDonate">
                  <AppIcon name="heart" :size="13" /> {{ $t("settings.reward") }}
                </button>
              </div>
            </div>
          </div>
        
  <HelpModal :open="helpOpen" @close="helpOpen = false" />
</template>
