<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import {
  ChevronDown,
  Play,
  Pause,
  SkipBack,
  SkipForward,
  Moon,
  Subtitles,
  Maximize2,
  Minimize2,
  Type,
  Disc3,
  Captions,
  FolderOpen,
  LocateFixed,
  X,
} from "@lucide/vue";
import { usePlayerStore } from "../stores/player";
import { useSettingsStore } from "../stores/settings";
import { player as playerApi, library as libraryApi } from "../lib/api";
import { formatCountdown, formatDuration } from "../lib/format";
import { parseSubtitles, type SubtitleCue } from "../lib/subtitle";
import type { Work } from "../lib/types";
import { userMessage } from "../lib/errors";

const router = useRouter();
const store = usePlayerStore();
const settingsStore = useSettingsStore();

const sleepOpen = ref(false);
const sleepOptions = [15, 30, 45, 60, 90];

const work = ref<Work | null>(null);

function numericOf(id: string): number {
  return Number(String(id || "").replace(/[^0-9]/g, "")) || 0;
}

async function loadWork(id: string) {
  const numeric = numericOf(id);
  if (!numeric) {
    work.value = null;
    return;
  }
  try {
    work.value = await libraryApi.getWork(settingsStore.value.baseUrl, numeric);
  } catch {
    work.value = null;
  }
}

watch(
  () => store.state.WorkID,
  (id) => {
    void loadWork(id);
  },
  { immediate: true },
);

const workTitle = computed(() => store.state.WorkTitle || work.value?.title || "");
const vasLabel = computed(() => (work.value?.vas ?? []).join(" / "));
const circleLabel = computed(() => work.value?.circle || "");
const trackLabel = computed(() => {
  const total = store.state.QueueLength;
  const index = store.state.QueueIndex + 1;
  if (total <= 0) return store.state.TrackTitle || "";
  return `Track ${index} / ${total}`;
});

const coverUrl = computed(() => store.state.CoverURL || work.value?.coverUrl || "");

const subtitleEnabled = computed(() => settingsStore.value.subtitleEnabled);
const subtitleOffsetMs = computed(() => settingsStore.value.subtitleOffsetMs);
const subtitleBgOpacity = computed(() => settingsStore.value.subtitleBgOpacity);

const size = ref<number>(settingsStore.value.subtitleFontSize);
watch(
  () => settingsStore.value.subtitleFontSize,
  (next) => {
    size.value = next;
  },
);

const remoteCues = ref<SubtitleCue[]>([]);
const localCues = ref<SubtitleCue[] | null>(null);
const localName = ref("");
const subtitleLoading = ref(false);
const subtitleError = ref("");
const subtitleNotice = ref("");

const activeCues = computed<SubtitleCue[]>(() => localCues.value ?? remoteCues.value);
const hasSubtitle = computed(() => activeCues.value.length > 0);
const subtitleSource = computed(() => (localCues.value ? "本地字幕" : "在线字幕"));

let subtitleToken = 0;

async function loadRemoteSubtitles(url: string) {
  subtitleToken += 1;
  const token = subtitleToken;
  remoteCues.value = [];
  subtitleError.value = "";
  if (!url) return;
  subtitleLoading.value = true;
  try {
    const res = await fetch(url, { cache: "force-cache" });
    if (!res.ok) throw new Error(`字幕加载失败（HTTP ${res.status}）`);
    const text = await res.text();
    if (token !== subtitleToken) return;
    const parsed = parseSubtitles(text);
    remoteCues.value = parsed;
    if (!parsed.length) subtitleError.value = "字幕格式无法解析";
  } catch (err) {
    if (token !== subtitleToken) return;
    subtitleError.value = userMessage(err);
  } finally {
    if (token === subtitleToken) subtitleLoading.value = false;
  }
}

watch(
  () => store.state.SubtitleURL,
  (url) => {
    void loadRemoteSubtitles(url);
  },
  { immediate: true },
);

const LOCAL_KEY_PREFIX = "orcawave.localSubtitle.";

function localKey(workId: string) {
  return LOCAL_KEY_PREFIX + (workId || "unknown");
}

function readLocalSubtitle(workId: string): SubtitleCue[] | null {
  try {
    const raw = localStorage.getItem(localKey(workId));
    if (!raw) return null;
    const data = JSON.parse(raw) as { name?: string; cues?: SubtitleCue[] };
    if (Array.isArray(data.cues) && data.cues.length) {
      localName.value = data.name ?? "";
      return data.cues;
    }
  } catch {
    // 存储不可用或内容损坏时忽略
  }
  return null;
}

watch(
  () => store.state.WorkID,
  (id) => {
    localCues.value = readLocalSubtitle(id);
    if (!localCues.value) localName.value = "";
  },
  { immediate: true },
);

const fileInput = ref<HTMLInputElement | null>(null);

function pickSubtitleFile() {
  fileInput.value?.click();
}

async function onSubtitleFile(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file) return;
  subtitleNotice.value = "";
  try {
    const text = await file.text();
    const parsed = parseSubtitles(text);
    if (!parsed.length) {
      subtitleError.value = "字幕格式无法解析，请使用 SRT 或 VTT";
      return;
    }
    localCues.value = parsed;
    localName.value = file.name;
    subtitleError.value = "";
    try {
      localStorage.setItem(localKey(store.state.WorkID), JSON.stringify({ name: file.name, cues: parsed }));
    } catch {
      subtitleNotice.value = "字幕已导入，但体积过大无法本地保存";
    }
  } catch (err) {
    subtitleError.value = userMessage(err);
  }
}

function removeLocalSubtitle() {
  localCues.value = null;
  localName.value = "";
  subtitleNotice.value = "已移除本地字幕";
  try {
    localStorage.removeItem(localKey(store.state.WorkID));
  } catch {
    // 忽略存储不可用
  }
}

function indexAt(cues: SubtitleCue[], time: number): number {
  let lo = 0;
  let hi = cues.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    const cue = cues[mid];
    if (time < cue.start) hi = mid - 1;
    else if (time >= cue.end) lo = mid + 1;
    else return mid;
  }
  return -1;
}

const currentTime = computed(() => store.state.Position + subtitleOffsetMs.value / 1000);
const currentCueIndex = computed(() =>
  subtitleEnabled.value ? indexAt(activeCues.value, currentTime.value) : -1,
);
const listRef = ref<HTMLElement | null>(null);
const followPaused = ref(false);
let programmaticScroll = false;
let scrollTimer = 0;

async function scrollToCurrent(smooth = true) {
  await nextTick();
  const list = listRef.value;
  if (!list) return;
  const row = list.querySelector<HTMLElement>('[data-active="true"]');
  if (!row) return;
  programmaticScroll = true;
  const target = row.offsetTop - list.clientHeight / 2 + row.clientHeight / 2;
  list.scrollTo({ top: Math.max(0, target), behavior: smooth ? "smooth" : "auto" });
  window.clearTimeout(scrollTimer);
  scrollTimer = window.setTimeout(() => (programmaticScroll = false), 520);
}

function onListScroll() {
  if (programmaticScroll) return;
  if (currentCueIndex.value >= 0) followPaused.value = true;
}

function onManualScroll() {
  if (currentCueIndex.value >= 0) followPaused.value = true;
}

function resumeFollow() {
  followPaused.value = false;
  void scrollToCurrent();
}

watch(currentCueIndex, (index) => {
  if (index >= 0 && !followPaused.value) void scrollToCurrent();
});

watch(hasSubtitle, (has) => {
  if (has) {
    followPaused.value = false;
    void scrollToCurrent(false);
  }
});

function seekToCue(cue: SubtitleCue) {
  followPaused.value = false;
  void store.seek(cue.start - subtitleOffsetMs.value / 1000);
}

async function toggleSubtitle() {
  await settingsStore.update({ subtitleEnabled: !subtitleEnabled.value });
}

function cycleSize() {
  const sizes = [18, 22, 26, 30, 36];
  const idx = sizes.indexOf(size.value);
  const next = sizes[(idx + 1) % sizes.length];
  size.value = next;
  void settingsStore.update({ subtitleFontSize: next });
}

const progress = computed(() => {
  if (!store.state.Duration) return 0;
  return Math.min(100, (store.state.Position / store.state.Duration) * 100);
});

const seekPreview = ref<number | null>(null);
const displayProgress = computed(() => (seekPreview.value !== null ? seekPreview.value : progress.value));

const remaining = computed(() => {
  const left = store.state.Duration - store.state.Position;
  return left > 0 ? formatDuration(left) : "--:--";
});

function onSeekInput(event: Event) {
  const target = event.target as HTMLInputElement;
  const value = Number(target.value);
  seekPreview.value = value;
  void store.seek(store.state.Duration * (value / 100));
}

function onSeekCommit() {
  seekPreview.value = null;
}

async function setSleep(minutes: number) {
  sleepOpen.value = false;
  await playerApi.setSleepTimer(minutes, settingsStore.value.sleepFadeSec || 0);
}

async function cancelSleep() {
  sleepOpen.value = false;
  await playerApi.cancelSleepTimer();
}

function exit() {
  router.push("/discover");
}

watch(
  () => store.state.SleepEndsAt,
  (v) => {
    if (!v) sleepOpen.value = false;
  },
);

type DisplayMode = "standard" | "cover";
const MODE_KEY = "orcawave.immersiveMode";
const mode = ref<DisplayMode>(readMode());

function readMode(): DisplayMode {
  try {
    const saved = localStorage.getItem(MODE_KEY);
    if (saved === "cover") return "cover";
  } catch {
    // 忽略存储不可用
  }
  return "standard";
}

function setMode(next: DisplayMode) {
  mode.value = next;
  try {
    localStorage.setItem(MODE_KEY, next);
  } catch {
    // 忽略存储不可用
  }
  if (next === "cover") revealControls();
}

const controlsVisible = ref(true);
let hideTimer = 0;

function revealControls() {
  controlsVisible.value = true;
  window.clearTimeout(hideTimer);
  hideTimer = window.setTimeout(() => {
    if (mode.value === "cover" && store.state.Playing) controlsVisible.value = false;
  }, 3000);
}

function onPointerMove() {
  if (mode.value === "cover") revealControls();
}

function toggleCoverMode() {
  setMode(mode.value === "cover" ? "standard" : "cover");
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === "Escape") exit();
  if (event.key === "f" || event.key === "F") toggleCoverMode();
}

onMounted(() => {
  window.addEventListener("keydown", onKeydown);
  window.addEventListener("pointermove", onPointerMove);
});

onUnmounted(() => {
  window.removeEventListener("keydown", onKeydown);
  window.removeEventListener("pointermove", onPointerMove);
  window.clearTimeout(hideTimer);
  window.clearTimeout(scrollTimer);
});

const showChrome = computed(() => mode.value !== "cover" || controlsVisible.value);
</script>

<template>
  <div class="fixed inset-0 z-40 flex flex-col" style="background: var(--bg-base)">
    <div class="pointer-events-none absolute inset-0 overflow-hidden">
      <img
        v-if="coverUrl"
        :src="coverUrl"
        alt=""
        class="h-full w-full scale-110 object-cover opacity-20 blur-3xl"
      />
      <div
        v-else
        class="h-full w-full opacity-60"
        style="background: radial-gradient(circle at 32% 28%, rgba(146, 119, 232, 0.16), transparent 58%), radial-gradient(circle at 72% 74%, rgba(146, 119, 232, 0.1), transparent 62%)"
      />
    </div>

    <header
      class="relative flex shrink-0 items-center justify-between px-6 py-4 transition-opacity duration-300"
      :class="showChrome ? 'opacity-100' : 'pointer-events-none opacity-0'"
      style="--wails-draggable: drag"
    >
      <button
        type="button"
        class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[12.5px]"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2); --wails-draggable: no-drag"
        @click="exit"
      >
        <ChevronDown :size="14" /> 收起
      </button>

      <div class="flex items-center gap-1.5" style="--wails-draggable: no-drag">
        <span class="mr-1 text-[12px]" style="color: var(--text-3)">
          {{ formatCountdown(store.state.SleepEndsAt) || "沉浸模式" }}
        </span>
        <button
          type="button"
          class="rounded-full px-2.5 py-1 text-[11.5px]"
          :style="
            mode === 'standard'
              ? 'background: rgba(146,119,232,0.12); color: var(--theme-1)'
              : 'color: var(--text-3)'
          "
          @click="setMode('standard')"
        >
          沉浸
        </button>
        <button
          type="button"
          class="rounded-full px-2.5 py-1 text-[11.5px]"
          :style="
            mode === 'cover'
              ? 'background: rgba(146,119,232,0.12); color: var(--theme-1)'
              : 'color: var(--text-3)'
          "
          @click="setMode('cover')"
        >
          纯封面
        </button>
      </div>
    </header>

    <main v-if="mode === 'standard'" class="relative flex min-h-0 flex-1 gap-10 px-10 pb-2">
      <section class="flex w-[42%] min-w-0 flex-col items-center justify-center gap-4">
        <div
          class="aspect-square w-full max-w-[360px] overflow-hidden rounded-[18px]"
          style="border: 1px solid var(--stroke); box-shadow: 0 24px 60px rgba(0, 0, 0, 0.5)"
        >
          <img v-if="coverUrl" :src="coverUrl" alt="" class="h-full w-full object-cover" />
          <div
            v-else
            class="flex h-full w-full items-center justify-center"
            style="background: linear-gradient(140deg, rgba(146, 119, 232, 0.16), rgba(23, 25, 31, 0.9))"
          >
            <Disc3 :size="56" style="color: var(--text-3)" />
          </div>
        </div>

        <div class="w-full max-w-[360px] text-center">
          <h1 class="truncate text-[21px] font-semibold leading-snug" style="color: var(--text-1)">
            {{ workTitle || "未在播放" }}
          </h1>
          <p v-if="vasLabel" class="mt-1.5 truncate text-[12.5px]" style="color: var(--text-2)">
            CV：{{ vasLabel }}
          </p>
          <p v-if="circleLabel" class="mt-0.5 truncate text-[12px]" style="color: var(--text-3)">
            Circle：{{ circleLabel }}
          </p>
          <div class="mt-3 flex flex-col items-center gap-0.5">
            <p class="truncate text-[13px]" style="color: var(--theme-1)">
              {{ store.state.TrackTitle || "未在播放" }}
            </p>
            <p class="text-[11px] tabular-nums" style="color: var(--text-3)">{{ trackLabel }}</p>
          </div>
        </div>
      </section>

      <section class="flex w-[58%] min-h-0 flex-col">
        <div
          class="relative flex min-h-0 flex-1 flex-col overflow-hidden rounded-[14px]"
          style="background: rgba(23, 25, 31, 0.5); border: 1px solid var(--stroke)"
        >
          <div
            class="flex shrink-0 items-center gap-2 px-4 py-2"
            style="border-bottom: 1px solid var(--stroke)"
          >
            <Subtitles :size="14" style="color: var(--text-2)" />
            <span class="text-[12px]" style="color: var(--text-2)">字幕</span>
            <span v-if="hasSubtitle" class="text-[10.5px]" style="color: var(--text-3)">
              {{ subtitleSource }}{{ localName ? ` · ${localName}` : "" }}
            </span>
            <span class="flex-1"></span>
            <button
              v-if="hasSubtitle"
              type="button"
              class="rounded-full px-2 py-0.5 text-[11px]"
              :style="
                subtitleEnabled
                  ? 'background: rgba(146,119,232,0.12); color: var(--theme-1)'
                  : 'color: var(--text-3)'
              "
              :aria-pressed="subtitleEnabled"
              @click="toggleSubtitle"
            >
              {{ subtitleEnabled ? "字幕开" : "字幕关" }}
            </button>
            <button
              v-if="hasSubtitle"
              type="button"
              class="flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px]"
              style="color: var(--text-3)"
              @click="cycleSize"
            >
              <Type :size="11" /> {{ size }}px
            </button>
            <button
              type="button"
              class="flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px]"
              style="color: var(--text-3)"
              @click="pickSubtitleFile"
            >
              <FolderOpen :size="11" /> 导入字幕
            </button>
            <button
              v-if="localCues"
              type="button"
              class="flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px]"
              style="color: var(--text-3)"
              title="移除本地字幕"
              @click="removeLocalSubtitle"
            >
              <X :size="11" /> 移除本地
            </button>
          </div>

          <div
            ref="listRef"
            class="relative min-h-0 flex-1 overflow-y-auto px-4 py-8"
            @scroll="onListScroll"
            @wheel="onManualScroll"
            @touchmove="onManualScroll"
          >
            <div v-if="hasSubtitle" class="mx-auto flex max-w-[640px] flex-col gap-1.5">
              <button
                v-for="(cue, i) in activeCues"
                :key="i"
                type="button"
                :data-active="i === currentCueIndex"
                class="w-full whitespace-pre-line rounded-[8px] px-3 py-1.5 text-left transition-colors"
                :style="{
                  fontSize: (i === currentCueIndex ? size : Math.max(13, size - 6)) + 'px',
                  lineHeight: 1.6,
                  color: i === currentCueIndex ? 'var(--text-1)' : 'var(--text-3)',
                  fontWeight: i === currentCueIndex ? 600 : 400,
                  background:
                    i === currentCueIndex
                      ? `rgba(23, 25, 31, ${subtitleBgOpacity})`
                      : 'transparent',
                }"
                @click="seekToCue(cue)"
              >
                {{ cue.text }}
              </button>
            </div>

            <div v-else class="flex h-full flex-col items-center justify-center gap-3 px-6 text-center">
              <Captions :size="34" style="color: var(--text-3)" />
              <p class="text-[13px]" style="color: var(--text-2)">
                {{ subtitleLoading ? "字幕加载中…" : "本作品暂无可用字幕" }}
              </p>
              <p v-if="subtitleError" class="text-[12px]" style="color: var(--err)">{{ subtitleError }}</p>
              <div class="mt-1 flex flex-col items-center gap-1">
                <p class="truncate text-[12.5px]" style="color: var(--text-2)">{{ workTitle }}</p>
                <p v-if="vasLabel" class="truncate text-[11.5px]" style="color: var(--text-3)">CV：{{ vasLabel }}</p>
                <p v-if="circleLabel" class="truncate text-[11.5px]" style="color: var(--text-3)">
                  Circle：{{ circleLabel }}
                </p>
              </div>
              <button
                type="button"
                class="mt-2 flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[12px]"
                style="background: rgba(146, 119, 232, 0.12); color: var(--theme-1); border: 1px solid rgba(146, 119, 232, 0.3)"
                @click="pickSubtitleFile"
              >
                <FolderOpen :size="13" /> 导入本地字幕
              </button>
              <p class="text-[11px]" style="color: var(--text-3)">支持 SRT / VTT，仅在本机保存</p>
            </div>
          </div>

          <button
            v-if="followPaused && hasSubtitle"
            type="button"
            class="absolute bottom-3 left-1/2 flex -translate-x-1/2 items-center gap-1.5 rounded-full px-3 py-1.5 text-[11.5px]"
            style="background: rgba(34, 38, 48, 0.96); border: 1px solid var(--stroke); color: var(--theme-1)"
            @click="resumeFollow"
          >
            <LocateFixed :size="12" /> 回到当前字幕
          </button>

          <p
            v-if="subtitleNotice"
            class="absolute bottom-3 right-3 rounded px-2 py-1 text-[10.5px]"
            style="background: rgba(34, 38, 48, 0.96); color: var(--text-3)"
          >
            {{ subtitleNotice }}
          </p>
        </div>
      </section>
    </main>

    <main
      v-else
      class="relative flex min-h-0 flex-1 items-center justify-center px-10 transition-all duration-300"
    >
      <div
        class="aspect-square w-[min(360px,60vh)] overflow-hidden rounded-[20px] transition-all duration-300"
        style="border: 1px solid var(--stroke); box-shadow: 0 24px 60px rgba(0, 0, 0, 0.55)"
        @dblclick="toggleCoverMode"
      >
        <img v-if="coverUrl" :src="coverUrl" alt="" class="h-full w-full object-cover" />
        <div
          v-else
          class="flex h-full w-full items-center justify-center"
          style="background: linear-gradient(140deg, rgba(146, 119, 232, 0.16), rgba(23, 25, 31, 0.9))"
        >
          <Disc3 :size="56" style="color: var(--text-3)" />
        </div>
      </div>

      <div
        class="absolute bottom-24 left-0 right-0 text-center transition-opacity duration-300"
        :class="controlsVisible ? 'opacity-100' : 'opacity-0'"
      >
        <h1 class="text-[22px] font-semibold" style="color: var(--text-1)">
          {{ store.state.TrackTitle || workTitle || "未在播放" }}
        </h1>
        <p class="mt-1 text-[12.5px]" style="color: var(--text-3)">{{ workTitle }}</p>
      </div>
    </main>

    <footer
      class="relative shrink-0 px-10 pb-6 pt-3 transition-opacity duration-300"
      :class="showChrome ? 'opacity-100' : 'pointer-events-none opacity-0'"
    >
      <div class="mx-auto flex w-full max-w-[900px] items-center gap-3">
        <span class="w-10 text-right text-[11px] tabular-nums" style="color: var(--text-3)">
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
        <span class="w-10 text-[11px] tabular-nums" style="color: var(--text-3)">-{{ remaining }}</span>
      </div>

      <div class="mt-3 flex items-center justify-center gap-6">
        <button type="button" style="color: var(--text-2)" aria-label="上一首" @click="store.previous()">
          <SkipBack :size="22" />
        </button>
        <button
          type="button"
          class="flex h-14 w-14 items-center justify-center rounded-full"
          style="background: var(--grad)"
          aria-label="播放/暂停"
          @click="store.toggle()"
        >
          <Pause v-if="store.state.Playing" :size="22" fill="currentColor" style="color: #fff" />
          <Play v-else :size="22" fill="currentColor" style="color: #fff" />
        </button>
        <button type="button" style="color: var(--text-2)" aria-label="下一首" @click="store.next()">
          <SkipForward :size="22" />
        </button>
      </div>

      <div class="mt-3 flex items-center justify-center gap-2">
        <div class="relative">
          <button
            type="button"
            class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[12.5px]"
            :style="
              store.state.SleepEndsAt
                ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
            "
            @click="sleepOpen = !sleepOpen"
          >
            <Moon :size="13" />
            {{ store.state.SleepEndsAt ? formatCountdown(store.state.SleepEndsAt) : "睡眠定时" }}
          </button>
          <div
            v-if="sleepOpen"
            class="absolute bottom-10 left-1/2 w-40 -translate-x-1/2 overflow-hidden rounded-lg py-1"
            style="background: rgba(34, 38, 48, 0.96); border: 1px solid var(--stroke)"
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
              class="block w-full px-3 py-1.5 text-left text-[12.5px]"
              style="color: var(--err)"
              @click="cancelSleep"
            >
              取消定时
            </button>
          </div>
        </div>

        <button
          type="button"
          class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[12.5px]"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
          :aria-label="mode === 'cover' ? '退出纯封面模式' : '进入纯封面模式'"
          @click="toggleCoverMode"
        >
          <Minimize2 v-if="mode === 'cover'" :size="13" />
          <Maximize2 v-else :size="13" />
          {{ mode === "cover" ? "退出纯封面" : "纯封面" }}
        </button>
      </div>

      <input
        ref="fileInput"
        type="file"
        accept=".srt,.vtt,.ass,.ssa,text/plain"
        class="hidden"
        @change="onSubtitleFile"
      />
    </footer>
  </div>
</template>