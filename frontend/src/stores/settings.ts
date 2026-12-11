import { defineStore } from "pinia";
import { ref } from "vue";
import { settings as settingsApi } from "../lib/api";
import type { Settings } from "../lib/types";

export const useSettingsStore = defineStore("settings", () => {
  const value = ref<Settings>({
    baseUrl: "https://api.asmr.one",
    language: "zh-cn",
    preferLossless: false,
    playbackRate: 1,
    volume: 0.7,
    mediaMode: "proxy",
    sleepFadeSec: 15,
    proxyUrl: "socks5://127.0.0.1:7890",
    historyEnabled: true,
    theme: "midnight",
    startPage: "discover",
    closeBehavior: "quit",
    repeatMode: "off",
    autoResume: "ask",
    keepRateOnTrackChange: true,
    subtitleEnabled: true,
    subtitleFontSize: 22,
    subtitleOffsetMs: 0,
    subtitleBgOpacity: 0.4,
    requestTimeoutSec: 15,
    cacheLimitMB: 2048,
    coverProtection: false,
  });
  const loaded = ref(false);

  async function load() {
    if (loaded.value) return value.value;
    value.value = await settingsApi.load();
    loaded.value = true;
    return value.value;
  }

  async function update(patch: Partial<Settings>) {
    const previous = value.value;
    const next = { ...previous, ...patch };
    value.value = next;
    try {
      await settingsApi.save(next);
    } catch (err) {
      value.value = previous;
      throw err;
    }
  }

  return { value, loaded, load, update };
});
