<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import AppSidebar from "./components/AppSidebar.vue";
import AppTitlebar from "./components/AppTitlebar.vue";
import AppPlaybar from "./components/AppPlaybar.vue";
import AppBanner from "./components/AppBanner.vue";
import NowPlayingPanel from "./components/NowPlayingPanel.vue";
import QueueDrawer from "./components/QueueDrawer.vue";
import { usePlayerStore } from "./stores/player";
import { useSettingsStore } from "./stores/settings";
import { useAppearanceStore } from "./stores/appearance";
import { applyCoverTheme, extractCoverTheme, resetCoverTheme } from "./lib/palette";
import { library, player as playerApi } from "./lib/api";

const playerStore = usePlayerStore();
const settingsStore = useSettingsStore();
const appearanceStore = useAppearanceStore();
const router = useRouter();
const audioEl = ref<HTMLAudioElement | null>(null);
const announceText = ref("");
const queueOpen = ref(false);

const PANEL_KEY = "orcawave.nowPlayingPanel";

function loadPanelOpen(): boolean {
  try {
    return localStorage.getItem(PANEL_KEY) !== "0";
  } catch {
    return true;
  }
}

const panelOpen = ref(loadPanelOpen());

function togglePanel() {
  panelOpen.value = !panelOpen.value;
  try {
    localStorage.setItem(PANEL_KEY, panelOpen.value ? "1" : "0");
  } catch {
    // 存储不可用时仅保留内存状态
  }
}

function currentNumericId(): number {
  const digits = playerStore.state.WorkID.replace(/^rj/i, "").replace(/[^0-9]/g, "");
  return Number(digits) || 0;
}

async function toggleFavoriteShortcut() {
  const id = currentNumericId();
  if (!id) return;
  try {
    const status = await library.favoriteStatus(settingsStore.value.baseUrl, id);
    await library.setFavorite(settingsStore.value.baseUrl, id, !status.favorite);
  } catch {
    // 快捷键失败不打断播放，界面上的收藏按钮会给出反馈
  }
}

async function addToQueueShortcut() {
  const id = currentNumericId();
  if (!id) return;
  try {
    await playerApi.appendQueue(settingsStore.value.baseUrl, id);
  } catch {
    // 忽略，队列抽屉会显示结果
  }
}

async function sleepShortcut() {
  await playerApi.setSleepTimer(30, 15);
}

watch(
  () =>
    [playerStore.state.WorkTitle, playerStore.state.TrackTitle, playerStore.playing] as const,
  ([workTitle, trackTitle, playing], prev) => {
    if (!trackTitle && !workTitle) {
      announceText.value = "";
      return;
    }
    if (prev && prev[1] === trackTitle && prev[2] === playing) return;
    const name = workTitle && trackTitle ? `${workTitle} · ${trackTitle}` : workTitle || trackTitle;
    announceText.value = playing ? `正在播放 ${name}` : `已暂停 ${name}`;
  },
);

function onKeydown(event: KeyboardEvent) {
  const target = event.target as HTMLElement | null;
  if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA")) return;

  const mod = event.metaKey || event.ctrlKey;
  if (mod && event.key.toLowerCase() === "k") {
    event.preventDefault();
    router.push("/search");
    return;
  }
  if (mod && event.key.toLowerCase() === "d") {
    event.preventDefault();
    void toggleFavoriteShortcut();
    return;
  }
  if (mod && event.key.toLowerCase() === "l") {
    event.preventDefault();
    void addToQueueShortcut();
    return;
  }
  if (mod && event.key === "ArrowUp") {
    event.preventDefault();
    void playerStore.setVolume(Math.min(1, playerStore.state.Volume + 0.05));
    return;
  }
  if (mod && event.key === "ArrowDown") {
    event.preventDefault();
    void playerStore.setVolume(Math.max(0, playerStore.state.Volume - 0.05));
    return;
  }
  switch (event.key) {
    case " ":
      event.preventDefault();
      void playerStore.toggle();
      break;
    case "ArrowRight":
      if (mod) void playerStore.next();
      break;
    case "ArrowLeft":
      if (mod) void playerStore.previous();
      break;
    case "s":
    case "S":
      if (!mod) void sleepShortcut();
      break;
    case "Escape":
      if (queueOpen.value) {
        queueOpen.value = false;
        break;
      }
      if (router.currentRoute.value.name === "player") router.push("/");
      break;
    default:
      break;
  }
}

let themeToken = 0;

async function syncCoverTheme(url: string) {
  themeToken += 1;
  const token = themeToken;
  if (!url) {
    resetCoverTheme();
    return;
  }
  const theme = await extractCoverTheme(url);
  if (token !== themeToken) return;
  applyCoverTheme(theme);
}

watch(() => playerStore.state.CoverURL, (url) => void syncCoverTheme(url), { immediate: true });

// 规格书 §16「封面保护」：窗口失焦时模糊全局封面，重新聚焦恢复。
const coverHidden = ref(false);

function onWindowBlur() {
  coverHidden.value = settingsStore.value.coverProtection;
}

function onWindowFocus() {
  coverHidden.value = false;
}

// 规格书 §16「启动时显示」：last 恢复上次页面，其余固定进入指定页面。
const LAST_ROUTE_KEY = "orcawave.lastRoute";
const START_PATHS = ["discover", "search", "favorites", "history", "downloads"] as const;

function resolveStartPath(startPage: string): string {
  if (startPage === "last") {
    try {
      const saved = sessionStorage.getItem(LAST_ROUTE_KEY);
      if (saved && saved.startsWith("/") && !saved.startsWith("/player")) return saved;
    } catch {
      // 存储不可用时回落发现页
    }
    return "/discover";
  }
  return START_PATHS.includes(startPage as (typeof START_PATHS)[number]) ? `/${startPage}` : "/discover";
}

router.afterEach((to) => {
  try {
    sessionStorage.setItem(LAST_ROUTE_KEY, String(to.fullPath));
  } catch {
    // 忽略存储不可用
  }
});

onMounted(async () => {
  appearanceStore.hydrate();
  const currentSettings = await settingsStore.load();
  // 设置里的主题是权威来源，外观 store 只负责落盘与跟随系统解析。
  appearanceStore.update({ theme: currentSettings.theme as "midnight" | "dim" | "system" });
  playerStore.setKeepRatePolicy(() => settingsStore.value.keepRateOnTrackChange);
  playerStore.applyDefaultRate(currentSettings.playbackRate);
  playerStore.bindAudio(audioEl.value);
  await playerStore.bindEvents();
  if (router.currentRoute.value.path === "/" || router.currentRoute.value.path === "/discover") {
    const start = resolveStartPath(currentSettings.startPage);
    if (start !== "/discover") await router.replace(start);
  }
  window.addEventListener("keydown", onKeydown);
  window.addEventListener("blur", onWindowBlur);
  window.addEventListener("focus", onWindowFocus);
});

onUnmounted(() => {
  window.removeEventListener("keydown", onKeydown);
  window.removeEventListener("blur", onWindowBlur);
  window.removeEventListener("focus", onWindowFocus);
});
</script>

<template>
  <div class="flex h-full flex-col" style="background: var(--bg-base)">
    <AppTitlebar :panel-open="panelOpen" @toggle-panel="togglePanel" />
    <AppBanner />
    <div class="flex min-h-0 flex-1">
      <AppSidebar />
      <main
        class="min-w-0 flex-1 overflow-y-auto transition-[filter] duration-200"
        :style="coverHidden ? 'filter: blur(18px)' : ''"
        @click="coverHidden && (coverHidden = false)"
      >
        <RouterView />
      </main>
      <NowPlayingPanel v-if="panelOpen" @close="togglePanel" />
    </div>
    <AppPlaybar @toggle-queue="queueOpen = !queueOpen" @immersive="router.push('/player')" />
    <QueueDrawer :open="queueOpen" @close="queueOpen = false" />
    <audio ref="audioEl" preload="metadata" class="hidden"></audio>
    <div class="sr-only" role="status" aria-live="polite" aria-atomic="true">{{ announceText }}</div>
  </div>
</template>