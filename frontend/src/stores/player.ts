import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { Events } from "@wailsio/runtime";
import { player as playerApi } from "../lib/api";
import type { PlayerState } from "../lib/types";

const emptyState = (): PlayerState => ({
  WorkID: "",
  WorkTitle: "",
  CoverURL: "",
  TrackIndex: 0,
  TrackTitle: "",
  StreamURL: "",
  SubtitleURL: "",
  Duration: 0,
  Position: 0,
  Playing: false,
  Volume: 0.8,
  Muted: false,
  Repeat: "off",
  QueueLength: 0,
  QueueIndex: 0,
  SleepEndsAt: 0,
  FadeSeconds: 0,
});

function numericIdOf(workId: string): number {
  const digits = workId.replace(/^rj/i, "").replace(/[^0-9]/g, "");
  return Number(digits) || 0;
}

export const usePlayerStore = defineStore("player", () => {
  const state = ref<PlayerState>(emptyState());
  const bound = ref(false);
  const audio = ref<HTMLAudioElement | null>(null);
  let sessionHandlersBound = false;

  const playing = computed(() => state.value.Playing);
  // 规格书 §16「切歌时保留速度」：默认保留，关闭后每次换源重置为 1×。
  let keepRateOnTrackChange = () => true;
  const retrying = ref(false);
  const retryAttempt = ref(0);
  const retryFailed = ref(false);
  let retryTimer: number | undefined;
  const hasTrack = computed(() => state.value.StreamURL !== "");
  const sleepRemaining = computed(() => state.value.SleepEndsAt);

  function bindAudio(el: HTMLAudioElement | null) {
    audio.value = el;
    if (!el) return;
    el.addEventListener("ended", onEnded);
    el.addEventListener("timeupdate", onTimeUpdate);
    el.addEventListener("loadedmetadata", onLoadedMetadata);
    el.addEventListener("error", onError);
    el.playbackRate = playbackRate.value;
    el.preservesPitch = true;
  }

  function onLoadedMetadata() {
    const el = audio.value;
    if (!el) return;
    if (Number.isFinite(el.duration) && el.duration > 0) {
      state.value.Duration = el.duration;
    }
    if (state.value.Position > 0) {
      el.currentTime = state.value.Position;
    }
  }

  function syncMediaPosition(el: HTMLAudioElement) {
    const session = navigator.mediaSession;
    if (!session || !("setPositionState" in session)) return;
    if (!Number.isFinite(el.duration) || el.duration <= 0) return;
    try {
      session.setPositionState({
        duration: el.duration,
        position: Math.min(el.currentTime, el.duration),
        playbackRate: el.playbackRate || 1,
      });
    } catch {
      // 位置状态不合法时忽略
    }
  }

  let lastReport = 0;
  let lastSave = 0;
  function onTimeUpdate() {
    const el = audio.value;
    if (!el) return;
    state.value.Position = el.currentTime;
    syncMediaPosition(el);
    const now = Date.now();
    if (now - lastReport > 4000) {
      lastReport = now;
      void playerApi.updatePosition(el.currentTime);
    }
    if (now - lastSave > 15000 && state.value.WorkID) {
      lastSave = now;
      void playerApi.saveProgress(
        state.value.WorkID,
        numericIdOf(state.value.WorkID),
        state.value.QueueIndex,
        Math.round(el.currentTime * 1000),
      );
    }
  }

  function onEnded() {
    void playerApi.next();
  }

  const RETRY_DELAYS = [1000, 3000, 5000];

  // 规格书 §17.4：播放错误只上报错误码与播放器状态，不上报完整媒体 URL。
  function mediaErrorCode(el: HTMLAudioElement): string {
    switch (el.error?.code) {
      case MediaError.MEDIA_ERR_ABORTED:
        return "MEDIA_ERR_ABORTED";
      case MediaError.MEDIA_ERR_NETWORK:
        return "MEDIA_ERR_NETWORK";
      case MediaError.MEDIA_ERR_DECODE:
        return "MEDIA_ERR_DECODE";
      case MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED:
        return "MEDIA_ERR_SRC_NOT_SUPPORTED";
      default:
        return "MEDIA_ERR_UNKNOWN";
    }
  }

  function reportError(code: string) {
    const el = audio.value;
    const playerState = !el
      ? "detached"
      : el.paused
        ? "paused"
        : el.readyState === HTMLMediaElement.HAVE_NOTHING
          ? "loading"
          : "playing";
    void playerApi.reportPlaybackError(code, playerState).catch(() => {
      // 日志上报失败不影响播放恢复流程
    });
  }

  function clearRetry() {
    if (retryTimer !== undefined) {
      window.clearTimeout(retryTimer);
      retryTimer = undefined;
    }
  }

  function resetRetry() {
    clearRetry();
    retrying.value = false;
    retryAttempt.value = 0;
    retryFailed.value = false;
  }

  function onError() {
    const el = audio.value;
    if (!el) return;
    reportError(mediaErrorCode(el));
    if (retryAttempt.value >= RETRY_DELAYS.length) {
      retryFailed.value = true;
      retrying.value = false;
      void playerApi.next();
      return;
    }
    const delay = RETRY_DELAYS[retryAttempt.value];
    retryAttempt.value += 1;
    retrying.value = true;
    clearRetry();
    retryTimer = window.setTimeout(() => {
      retryTimer = undefined;
      const target = audio.value;
      if (!target) return;
      target.load();
      if (state.value.Playing) {
        void target.play().catch(() => {
          // 下一轮 error 事件会继续重试
        });
      }
    }, delay);
  }

  function syncMediaSession() {
    const session = navigator.mediaSession;
    if (!session) return;
    const track = state.value.TrackTitle || state.value.WorkTitle;
    if (!track) {
      session.metadata = null;
      session.playbackState = "none";
      return;
    }
    if (typeof MediaMetadata !== "undefined") {
      session.metadata = new MediaMetadata({
        title: state.value.TrackTitle || state.value.WorkTitle,
        artist: state.value.WorkTitle,
        album: "OrcaWave",
        artwork: state.value.CoverURL
          ? [{ src: state.value.CoverURL, sizes: "512x512", type: "image/jpeg" }]
          : [],
      });
    }
    session.playbackState = state.value.Playing ? "playing" : "paused";
  }

  function bindMediaSession() {
    const session = navigator.mediaSession;
    if (!session || sessionHandlersBound) return;
    sessionHandlersBound = true;
    const handlers: [MediaSessionAction, MediaSessionActionHandler][] = [
      ["play", () => void toggle()],
      ["pause", () => void toggle()],
      ["previoustrack", () => void previous()],
      ["nexttrack", () => void next()],
      [
        "seekto",
        (details) => {
          if (typeof details.seekTime === "number") void seek(details.seekTime);
        },
      ],
    ];
    for (const [action, handler] of handlers) {
      try {
        session.setActionHandler(action, handler);
      } catch {
        // 平台不支持该动作时忽略
      }
    }
  }

  function applyState(next: PlayerState) {
    const prevUrl = state.value.StreamURL;
    state.value = next;
    syncMediaSession();
    const el = audio.value;
    if (!el) return;
    if (next.StreamURL && next.StreamURL !== prevUrl) {
      resetRetry();
      el.src = next.StreamURL;
      el.load();
      el.currentTime = 0;
      if (!keepRateOnTrackChange()) {
        playbackRate.value = 1;
      }
      // 换源会把 playbackRate 重置回 1，这里按用户偏好重新套用
      el.playbackRate = playbackRate.value;
      el.preservesPitch = true;
    }
    el.volume = next.Muted ? 0 : next.Volume;
    if (next.Playing && el.paused) {
      void el.play().catch(() => {
        state.value.Playing = false;
      });
    }
    if (!next.Playing && !el.paused) {
      el.pause();
    }
  }

  async function bindEvents() {
    if (bound.value) return;
    bound.value = true;
    bindMediaSession();
    applyState(await playerApi.state());
    Events.On("player:state", (ev: { data: PlayerState }) => applyState(ev.data));
    Events.On("player:track", (ev: { data: PlayerState }) => applyState(ev.data));
    Events.On("player:sleep-ended", (ev: { data: PlayerState }) => applyState(ev.data));
  }

  async function toggle() {
    await playerApi.toggle();
  }

  async function next() {
    await playerApi.next();
  }

  async function previous() {
    await playerApi.previous();
  }

  async function seek(seconds: number) {
    const el = audio.value;
    if (el) el.currentTime = seconds;
    await playerApi.seek(seconds);
  }

  async function setVolume(v: number) {
    await playerApi.setVolume(v);
  }

  const RATE_KEY = "orcawave.playbackRate";

  function loadRate(): number {
    try {
      const raw = Number(localStorage.getItem(RATE_KEY));
      return raw > 0 && raw <= 4 ? raw : 1;
    } catch {
      return 1;
    }
  }

  const playbackRate = ref(loadRate());

  function applyPlaybackRate(rate: number) {
    playbackRate.value = rate;
    const el = audio.value;
    if (el) {
      el.playbackRate = rate;
      el.preservesPitch = true;
    }
  }

  // applyDefaultRate 在启动时把设置页的「默认倍速」灌入播放器，
  // 但用户手动调过的倍速（localStorage 已存在）优先，避免覆盖用户选择。
  function applyDefaultRate(rate: number) {
    try {
      if (localStorage.getItem(RATE_KEY) !== null) return;
    } catch {
      return;
    }
    if (!Number.isFinite(rate) || rate < 0.5 || rate > 4) return;
    applyPlaybackRate(rate);
  }

  // setKeepRatePolicy 由 App.vue 注入全局设置，避免 store 直接依赖设置 store。
  function setKeepRatePolicy(fn: () => boolean) {
    keepRateOnTrackChange = fn;
  }

  function setPlaybackRate(rate: number) {
    const clamped = Math.min(4, Math.max(0.5, rate));
    applyPlaybackRate(clamped);
    try {
      localStorage.setItem(RATE_KEY, String(clamped));
    } catch {
      // 存储不可用时仅保留内存状态
    }
    syncMediaPositionFromAudio();
  }

  function syncMediaPositionFromAudio() {
    const el = audio.value;
    if (el) syncMediaPosition(el);
  }

  async function cycleRepeat() {
    const order = ["off", "one", "queue"] as const;
    const idx = order.indexOf(state.value.Repeat as (typeof order)[number]);
    const nextMode = order[(idx + 1) % order.length];
    await playerApi.setRepeat(nextMode);
  }

  return {
    state,
    playing,
    retrying,
    retryAttempt,
    retryFailed,
    hasTrack,
    sleepRemaining,
    bindAudio,
    bindEvents,
    toggle,
    next,
    previous,
    seek,
    setVolume,
    playbackRate,
    setPlaybackRate,
    setKeepRatePolicy,
    applyDefaultRate,
    cycleRepeat,
  };
});