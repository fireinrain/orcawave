<script setup lang="ts">
import { computed, ref, watch } from "vue";
import {
  Play,
  Pause,
  SkipBack,
  SkipForward,
  RotateCcw,
  RotateCw,
  ListMusic,
  Repeat,
  Repeat1,
  Volume2,
  VolumeX,
  Moon,
  Maximize2,
  Captions,
  Heart,
} from "@lucide/vue";
import { usePlayerStore } from "../stores/player";
import { useSettingsStore } from "../stores/settings";
import { library, player as playerApi } from "../lib/api";
import { formatDuration } from "../lib/format";

const store = usePlayerStore();
const settingsStore = useSettingsStore();
const volumeOpen = ref(false);
const sleepOpen = ref(false);
const rateOpen = ref(false);

const rateOptions = [0.5, 0.75, 1, 1.25, 1.5, 2] as const;

const rateLabel = computed(() => {
  const r = store.playbackRate;
  return r === 1 ? "1×" : `${r}×`;
});

function pickRate(rate: number) {
  store.setPlaybackRate(rate);
  rateOpen.value = false;
}

const favorite = ref(false);
const favoriteBusy = ref(false);
let favoriteToken = 0;

const numericId = computed(() => {
  const digits = store.state.WorkID.replace(/^rj/i, "").replace(/[^0-9]/g, "");
  return Number(digits) || 0;
});

async function refreshFavorite() {
  favoriteToken += 1;
  const token = favoriteToken;
  favorite.value = false;
  if (!numericId.value) return;
  try {
    const status = await library.favoriteStatus(settingsStore.value.baseUrl, numericId.value);
    if (token === favoriteToken) favorite.value = status.favorite;
  } catch {
    if (token === favoriteToken) favorite.value = false;
  }
}

async function toggleFavorite() {
  if (!numericId.value || favoriteBusy.value) return;
  favoriteBusy.value = true;
  const next = !favorite.value;
  favorite.value = next;
  try {
    await library.setFavorite(settingsStore.value.baseUrl, numericId.value, next);
  } catch {
    favorite.value = !next;
  } finally {
    favoriteBusy.value = false;
  }
}

watch(() => store.state.WorkID, () => void refreshFavorite(), { immediate: true });

const progress = computed(() => {
  const duration = store.state.Duration;
  if (!duration) return 0;
  return Math.min(100, (store.state.Position / duration) * 100);
});

const seekPreview = ref<number | null>(null);

// 站点播放条是「后退 5 秒 / 前进 30 秒」，不是对称的 ±10。
const BACK_SECONDS = 5;
const FORWARD_SECONDS = 30;

function seekBy(delta: number) {
  const total = store.state.Duration || 0;
  const current = store.state.Position || 0;
  const next = Math.min(Math.max(0, current + delta), total > 0 ? total : current + delta);
  seekPreview.value = null;
  void store.seek(next);
}
const displayProgress = computed(() => (seekPreview.value !== null ? seekPreview.value : progress.value));

const sleepOptions = [15, 30, 45, 60, 90];
const customSleep = ref(20);

function onSeekInput(event: Event) {
  const target = event.target as HTMLInputElement;
  const value = Number(target.value);
  seekPreview.value = value;
  void store.seek(store.state.Duration * (value / 100));
}

function onSeekCommit() {
  seekPreview.value = null;
}

let lastVolume = 0.8;

function onVolumeInput(event: Event) {
  const target = event.target as HTMLInputElement;
  const value = Number(target.value) / 100;
  if (value > 0) lastVolume = value;
  void store.setVolume(value);
}

function toggleMute() {
  const current = store.state.Muted ? 0 : store.state.Volume;
  if (current > 0) {
    lastVolume = current;
    void store.setVolume(0);
    return;
  }
  void store.setVolume(lastVolume || 0.8);
}

function onVolumeWheel(event: WheelEvent) {
  event.preventDefault();
  const base = store.state.Muted ? 0 : store.state.Volume;
  const step = event.deltaY < 0 ? 0.05 : -0.05;
  const next = Math.min(1, Math.max(0, Math.round((base + step) * 100) / 100));
  if (next > 0) lastVolume = next;
  volumeOpen.value = true;
  void store.setVolume(next);
}

async function setSleep(minutes: number) {
  sleepOpen.value = false;
  await playerApi.setSleepTimer(minutes, settingsStore.value.sleepFadeSec || 0);
}

async function cancelSleep() {
  sleepOpen.value = false;
  await playerApi.cancelSleepTimer();
}

function sleepRemainingMinutes(): number {
  const remaining = store.state.Duration - store.state.Position;
  if (!Number.isFinite(remaining) || remaining <= 0) return 0;
  return Math.max(1, Math.ceil(remaining / 60));
}

async function sleepUntilTrackEnd() {
  const minutes = sleepRemainingMinutes();
  if (!minutes) return;
  await setSleep(minutes);
}

async function setCustomSleep() {
  const minutes = Number(customSleep.value);
  if (!Number.isFinite(minutes) || minutes <= 0) return;
  await setSleep(Math.min(720, Math.round(minutes)));
}

const repeatIcon = computed(() => (store.state.Repeat === "one" ? Repeat1 : Repeat));

// 规格书 §7.1 / §7.6：队列入口显示待播放数量。
const upcomingCount = computed(() => {
  const total = store.state.QueueLength || 0;
  const index = store.state.QueueIndex || 0;
  return Math.max(0, total - index - 1);
});

const emit = defineEmits<{ toggleQueue: []; immersive: [] }>();
</script>

<template>
  <footer
    class="flex h-[84px] shrink-0 items-center gap-4 px-4"
    style="border-top: 1px solid var(--stroke); background: rgba(255, 255, 255, 0.02)"
  >
    <div class="flex w-[28%] min-w-0 items-center gap-3">
      <div
        class="h-12 w-12 shrink-0 overflow-hidden rounded-[8px]"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
      >
        <img
          v-if="store.state.CoverURL"
          :src="store.state.CoverURL"
          alt=""
          class="h-full w-full object-cover"
        />
      </div>
      <div class="min-w-0 flex-1">
        <p
          class="truncate text-[14px] font-medium"
          style="color: var(--text-1)"
          :title="store.state.WorkTitle || '未在播放'"
        >
          {{ store.state.WorkTitle || "未在播放" }}
        </p>
        <p class="truncate text-[11.5px]" style="color: var(--text-3)" :title="store.state.TrackTitle">
          {{ store.state.TrackTitle || "选择一部作品开始" }}
        </p>
        <p v-if="store.retrying" class="truncate text-[11px]" style="color: var(--theme-1)">
          播放中断，正在重试（{{ store.retryAttempt }}/3）…
        </p>
        <p v-else-if="store.retryFailed" class="truncate text-[11px]" style="color: var(--color-err)">
          重试失败，已跳到下一轨
        </p>
      </div>
      <button
        type="button"
        class="ml-auto shrink-0 rounded p-1.5 transition-colors disabled:opacity-40"
        :style="favorite ? 'color: var(--theme-1)' : 'color: var(--text-3)'"
        :aria-label="favorite ? '取消收藏' : '收藏'"
        :aria-pressed="favorite"
        :disabled="favoriteBusy || !numericId"
        @click="toggleFavorite"
      >
        <Heart :size="15" :fill="favorite ? 'currentColor' : 'none'" />
      </button>
    </div>

    <div class="flex w-[48%] flex-col items-center gap-1">
      <div class="flex items-center gap-3">
        <button type="button" aria-label="上一首" style="color: var(--text-2)" @click="store.previous()">
          <SkipBack :size="17" />
        </button>
        <button
          type="button"
          class="relative flex h-7 w-7 items-center justify-center rounded-full"
          style="color: var(--text-3)"
          aria-label="后退 5 秒"
          title="后退 5 秒"
          @click="seekBy(-BACK_SECONDS)"
        >
          <RotateCcw :size="15" />
          <span class="absolute text-[8px] font-semibold" style="color: var(--text-2)">5</span>
        </button>
        <button
          type="button"
          class="flex h-10 w-10 items-center justify-center rounded-full"
          style="background: var(--grad)"
          aria-label="播放/暂停"
          @click="store.toggle()"
        >
          <Pause v-if="store.state.Playing" :size="18" fill="currentColor" style="color: #fff" />
          <Play v-else :size="18" fill="currentColor" style="color: #fff" />
        </button>
        <button
          type="button"
          class="relative flex h-7 w-7 items-center justify-center rounded-full"
          style="color: var(--text-3)"
          aria-label="前进 30 秒"
          title="前进 30 秒"
          @click="seekBy(FORWARD_SECONDS)"
        >
          <RotateCw :size="15" />
          <span class="absolute text-[8px] font-semibold" style="color: var(--text-2)">30</span>
        </button>
        <button type="button" aria-label="下一首" style="color: var(--text-2)" @click="store.next()">
          <SkipForward :size="17" />
        </button>
      </div>

      <div class="flex w-full max-w-[520px] items-center gap-2">
        <span class="w-10 shrink-0 text-right text-[11px] tabular-nums" style="color: var(--text-3)">
          {{ formatDuration(store.state.Position) }}
        </span>
        <input
          type="range"
          min="0"
          max="100"
          step="0.1"
          :value="displayProgress"
          class="h-1 w-full cursor-pointer appearance-none rounded-full"
          :style="{
            background: 'linear-gradient(to right, var(--theme-1), var(--theme-2)) no-repeat, var(--bg-elev-2)',
            backgroundSize: displayProgress + '% 100%',
          }"
          aria-label="播放进度"
          @input="onSeekInput"
          @change="onSeekCommit"
          @pointerup="onSeekCommit"
        />
        <span class="w-10 shrink-0 text-[11px] tabular-nums" style="color: var(--text-3)">
          {{ formatDuration(store.state.Duration) }}
        </span>
      </div>
    </div>

    <div
      class="flex w-[24%] min-w-[200px] items-center justify-end gap-1.5 max-[1079px]:w-auto"
      style="color: var(--text-2)"
    >
      <button
        type="button"
        class="rounded p-1.5"
        aria-label="字幕"
        title="打开沉浸播放器查看字幕"
        @click="emit('immersive')"
      >
        <Captions :size="16" />
      </button>
      <button
        type="button"
        class="relative rounded p-1.5"
        :aria-label="`播放队列，待播放 ${upcomingCount} 首`"
        :title="upcomingCount > 0 ? `播放队列 · 待播放 ${upcomingCount} 首` : '播放队列'"
        @click="emit('toggleQueue')"
      >
        <ListMusic :size="16" />
        <span
          v-if="upcomingCount > 0"
          class="absolute -right-0.5 -top-0.5 flex h-[15px] min-w-[15px] items-center justify-center rounded-full px-1 text-[9.5px] font-medium tabular-nums"
          style="background: var(--theme-1); color: #fff"
        >
          {{ upcomingCount > 99 ? "99+" : upcomingCount }}
        </span>
      </button>
      <button
        type="button"
        class="rounded p-1.5"
        :style="store.state.Repeat !== 'off' ? 'color: var(--theme-1)' : ''"
        aria-label="循环模式"
        @click="store.cycleRepeat()"
      >
        <component :is="repeatIcon" :size="16" />
      </button>

      <div class="relative">
        <button
          type="button"
          class="rounded px-1.5 py-1 text-[11.5px] tabular-nums"
          :style="store.playbackRate !== 1 ? 'color: var(--theme-1)' : ''"
          aria-label="播放倍速"
          :aria-expanded="rateOpen"
          @click="rateOpen = !rateOpen"
        >
          {{ rateLabel }}
        </button>
        <div
          v-if="rateOpen"
          class="absolute bottom-9 right-0 w-28 overflow-hidden rounded-lg py-1"
          style="background: rgba(34, 38, 48, 0.95); border: 1px solid var(--stroke)"
        >
          <button
            v-for="rate in rateOptions"
            :key="rate"
            type="button"
            class="flex w-full items-center justify-between px-3 py-1.5 text-left text-[12.5px]"
            :style="store.playbackRate === rate ? 'color: var(--theme-1)' : 'color: var(--text-2)'"
            @click="pickRate(rate)"
          >
            <span>{{ rate }}×</span>
            <span v-if="store.playbackRate === rate">✓</span>
          </button>
        </div>
      </div>

      <div class="relative">
        <button
          type="button"
          class="rounded p-1.5"
          aria-label="音量"
          @mouseenter="volumeOpen = true"
          @wheel.prevent="onVolumeWheel"
          @click="toggleMute"
        >
          <VolumeX v-if="store.state.Muted || store.state.Volume === 0" :size="16" />
          <Volume2 v-else :size="16" />
        </button>
        <div
          v-if="volumeOpen"
          class="absolute bottom-9 right-0 flex h-8 w-28 items-center rounded-full px-3"
          style="background: rgba(34, 38, 48, 0.9); border: 1px solid var(--stroke)"
          @mouseleave="volumeOpen = false"
        >
          <input
            type="range"
            min="0"
            max="100"
            :value="store.state.Volume * 100"
            class="h-1 w-full cursor-pointer appearance-none rounded-full"
            style="background: var(--bg-elev-2)"
            aria-label="音量"
            @input="onVolumeInput"
          />
        </div>
      </div>

      <div class="relative">
        <button
          type="button"
          class="rounded p-1.5"
          :style="store.state.SleepEndsAt ? 'color: var(--theme-1)' : ''"
          aria-label="睡眠定时"
          @click="sleepOpen = !sleepOpen"
        >
          <Moon :size="16" />
        </button>
        <div
          v-if="sleepOpen"
          class="absolute bottom-9 right-0 w-40 overflow-hidden rounded-lg py-1"
          style="background: rgba(34, 38, 48, 0.95); border: 1px solid var(--stroke)"
        >
          <button
            v-for="minutes in sleepOptions"
            :key="minutes"
            type="button"
            class="block w-full px-3 py-1.5 text-left text-[12.5px]"
            style="color: var(--text-2)"
            @click="setSleep(minutes)"
          >
            {{ minutes }} 分钟后停止
          </button>
          <button
            type="button"
            class="block w-full px-3 py-1.5 text-left text-[12.5px] disabled:opacity-50"
            style="color: var(--text-2)"
            :disabled="sleepRemainingMinutes() === 0"
            @click="sleepUntilTrackEnd"
          >
            播完当前曲目（约 {{ sleepRemainingMinutes() }} 分钟）
          </button>
          <div class="flex items-center gap-1 px-3 py-1.5">
            <input
              v-model.number="customSleep"
              type="number"
              min="1"
              max="720"
              class="w-14 rounded px-1.5 py-0.5 text-[12px] outline-none"
              style="background: var(--bg-elev-2); color: var(--text-1); border: 1px solid var(--stroke)"
              aria-label="自定义睡眠分钟数"
            />
            <span class="text-[12px]" style="color: var(--text-3)">分钟后停止</span>
            <button type="button" class="ml-auto text-[12px]" style="color: var(--theme-1)" @click="setCustomSleep">
              确定
            </button>
          </div>
          <div class="my-1 h-px" style="background: var(--stroke)"></div>
          <button
            type="button"
            class="block w-full px-3 py-1.5 text-left text-[12.5px]"
            style="color: var(--color-err)"
            @click="cancelSleep"
          >
            取消定时
          </button>
        </div>
      </div>

      <button type="button" class="rounded p-1.5" aria-label="全屏" @click="emit('immersive')">
        <Maximize2 :size="16" />
      </button>
    </div>
  </footer>
</template>