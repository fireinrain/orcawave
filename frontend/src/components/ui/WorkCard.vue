<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import {
  Play,
  Pause,
  Subtitles,
  ListPlus,
  Copy,
  ExternalLink,
  Download,
  FolderPlus,
  FolderMinus,
  X,
  Heart,
  Volume2,
} from "@lucide/vue";
import type { Work } from "../../lib/types";
import { formatDuration } from "../../lib/format";
import { library, player } from "../../lib/api";
import { useSettingsStore } from "../../stores/settings";
import PlaylistDialog from "./PlaylistDialog.vue";
import { userMessage } from "../../lib/errors";

const props = withDefaults(
  defineProps<{
    work: Work;
    playing?: boolean;
    progress?: number;
    removable?: boolean;
    removeLabel?: string;
  }>(),
  { playing: false, progress: 0, removable: false, removeLabel: "移出当前列表" },
);
const emit = defineEmits<{ play: [Work]; open: [Work]; remove: [Work] }>();

const settingsStore = useSettingsStore();

const subtitleLabel = computed(() => (props.work.hasSubtitle ? "含字幕" : ""));
const progressWidth = computed(() => `${Math.min(100, Math.max(0, props.progress ?? 0))}%`);

const ratingText = computed(() => {
  const r = props.work.rating || 0;
  return r > 0 ? r.toFixed(1) : "";
});

const dlText = computed(() => {
  const n = props.work.dlCount || 0;
  if (n >= 10000) return `${(n / 10000).toFixed(1)}w`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return n > 0 ? String(n) : "";
});

const editionLabel = computed(() => {
  const editions = props.work.editions ?? [];
  const lang = editions.find((e) => e.lang)?.lang ?? "";
  if (!lang) return "";
  const map: Record<string, string> = {
    CHI_HANS: "简中",
    CHI_HANT: "繁中",
    JPN: "日文",
    ENG: "英文",
    KOR: "韩文",
  };
  return map[lang] ?? lang;
});

const coverRef = ref<HTMLElement | null>(null);
const coverVisible = ref(false);
let coverObserver: IntersectionObserver | null = null;

function setupCoverObserver() {
  if (typeof IntersectionObserver === "undefined") {
    coverVisible.value = true;
    return;
  }
  coverObserver?.disconnect();
  coverObserver = new IntersectionObserver(
    (entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return;
      coverVisible.value = true;
      coverObserver?.disconnect();
      coverObserver = null;
    },
    { rootMargin: "300px 0px" },
  );
  if (coverRef.value) coverObserver.observe(coverRef.value);
}

const favoriteBusy = ref(false);
const favorited = ref(false);

async function toggleFavorite(event: MouseEvent) {
  event.stopPropagation();
  if (favoriteBusy.value) return;
  favoriteBusy.value = true;
  try {
    const baseUrl = settingsStore.value.baseUrl;
    const status = favorited.value
      ? { favorite: true }
      : await library.favoriteStatus(baseUrl, props.work.numericId);
    const next = !status.favorite;
    await library.setFavorite(baseUrl, props.work.numericId, next);
    favorited.value = next;
    flash(next ? "已收藏" : "已取消收藏");
  } catch (err) {
    flash(userMessage(err));
  } finally {
    favoriteBusy.value = false;
  }
}

const menuOpen = ref(false);
const playlistOpen = ref(false);
const menuPos = ref({ x: 0, y: 0 });
const notice = ref("");
const busy = ref(false);

const MENU_WIDTH = 196;
const MENU_HEIGHT = 252;

function openMenu(event: MouseEvent) {
  event.preventDefault();
  const maxX = window.innerWidth - MENU_WIDTH - 8;
  const maxY = window.innerHeight - MENU_HEIGHT - 8;
  menuPos.value = {
    x: Math.min(event.clientX, Math.max(8, maxX)),
    y: Math.min(event.clientY, Math.max(8, maxY)),
  };
  menuOpen.value = true;
}

function closeMenu() {
  menuOpen.value = false;
}

function flash(message: string) {
  menuOpen.value = false;
  notice.value = message;
  window.setTimeout(() => (notice.value = ""), 2400);
}

async function addToQueue() {
  busy.value = true;
  try {
    const size = await player.appendQueue(settingsStore.value.baseUrl, props.work.numericId);
    flash(`已加入队列，共 ${size} 轨`);
  } catch (err) {
    flash(userMessage(err));
  } finally {
    busy.value = false;
  }
}

async function copyWorkNo() {
  const text = props.work.workNo || `RJ${String(props.work.numericId).padStart(8, "0")}`;
  try {
    await navigator.clipboard.writeText(text);
    flash(`已复制 ${text}`);
  } catch {
    flash("复制失败，请手动复制");
  }
}

async function openInBrowser() {
  const url = `${settingsStore.value.baseUrl.replace(/\/+$/, "")}/work/${props.work.numericId}`;
  try {
    const { Browser } = await import("@wailsio/runtime");
    await Browser.OpenURL(url);
    flash("已在浏览器中打开");
  } catch {
    flash("无法打开浏览器");
  }
}

function notYet(label: string) {
  flash(`「${label}」在 M4 阶段开放，当前可在线播放`);
}

function openPlaylistPicker() {
  menuOpen.value = false;
  playlistOpen.value = true;
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === "Escape") closeMenu();
}

let clickTimer: number | undefined;

function clearClickTimer() {
  if (clickTimer !== undefined) {
    window.clearTimeout(clickTimer);
    clickTimer = undefined;
  }
}

function handleClick() {
  if (clickTimer !== undefined) return;
  clickTimer = window.setTimeout(() => {
    clickTimer = undefined;
    emit("open", props.work);
  }, 220);
}

function handleDoubleClick() {
  clearClickTimer();
  emit("play", props.work);
}

onMounted(() => {
  setupCoverObserver();
  window.addEventListener("click", closeMenu);
  window.addEventListener("keydown", onKeydown);
  window.addEventListener("resize", closeMenu);
});

onUnmounted(() => {
  coverObserver?.disconnect();
  coverObserver = null;
  clearClickTimer();
  window.removeEventListener("click", closeMenu);
  window.removeEventListener("keydown", onKeydown);
  window.removeEventListener("resize", closeMenu);
});
</script>

<template>
  <article
    role="button"
    tabindex="0"
    class="group relative cursor-pointer"
    :aria-label="playing ? `${work.title}（正在播放）` : work.title"
    @keydown.enter.prevent="emit('play', work)"
    @keydown.space.prevent="emit('open', work)"
    @click="handleClick"
    @dblclick="handleDoubleClick"
    @contextmenu="openMenu"
  >
    <div
      ref="coverRef"
      class="relative aspect-square w-full overflow-hidden rounded-[11px] transition-transform duration-200 group-hover:-translate-y-[2px] motion-reduce:group-hover:translate-y-0"
      style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
      :style="playing ? 'border-color: var(--theme-1)' : ''"
    >
      <img
        v-if="work.coverUrl && coverVisible"
        :src="work.coverUrl"
        :alt="work.title"
        loading="lazy"
        decoding="async"
        class="h-full w-full object-cover transition-transform duration-200 group-hover:scale-[1.03]"
      />
      <div
        v-else-if="work.coverUrl"
        class="h-full w-full animate-pulse"
        style="background: var(--bg-elev-2)"
        aria-hidden="true"
      ></div>
      <div v-else class="flex h-full w-full items-center justify-center text-[13px]" style="color: var(--text-3)">
        无封面
      </div>

      <button
        type="button"
        class="absolute bottom-2 right-2 flex h-9 w-9 translate-y-2 items-center justify-center rounded-full opacity-0 transition-all duration-200 group-hover:translate-y-0 group-hover:opacity-100"
        style="background: var(--grad); box-shadow: 0 6px 18px rgba(0, 0, 0, 0.45)"
        aria-label="播放"
        @click.stop="emit('play', work)"
      >
        <Pause v-if="playing" :size="16" fill="currentColor" style="color: #fff" />
        <Play v-else :size="16" fill="currentColor" style="color: #fff" />
      </button>

      <button
        v-if="removable"
        type="button"
        class="absolute left-2 top-2 z-10 flex h-6 w-6 items-center justify-center rounded-full opacity-0 transition-opacity group-hover:opacity-100"
        style="background: rgba(23, 25, 31, 0.72); border: 1px solid var(--stroke); color: var(--text-2)"
        :aria-label="removeLabel"
        :title="removeLabel"
        @click.stop="emit('remove', work)"
      >
        <X :size="12" />
      </button>

      <div
        v-if="playing"
        class="absolute bottom-2 left-2 z-10 flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px]"
        style="background: rgba(23, 25, 31, 0.82); border: 1px solid var(--stroke); color: var(--text-1)"
      >
        <Volume2 :size="11" style="color: var(--theme-1)" />
        正在播放
      </div>

      <div
        v-if="work.hasSubtitle"
        class="absolute top-2 flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px]"
        :style="`left: ${removable ? 36 : 8}px; background: rgba(23, 25, 31, 0.72); border: 1px solid var(--stroke); color: var(--text-2)`"
      >
        <Subtitles :size="11" />
        {{ subtitleLabel }}
      </div>

      <div
        v-if="work.progressLabel"
        class="absolute right-2 top-2 z-10 flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px]"
        style="background: rgba(146, 119, 232, 0.85); color: #fff"
        :title="`我的进度：${work.progressLabel}`"
      >
        {{ work.progressLabel }}
      </div>

      <button
        type="button"
        class="absolute right-2 z-10 flex h-7 w-7 items-center justify-center rounded-full transition-opacity"
        :class="favorited ? 'opacity-100' : 'opacity-0 group-hover:opacity-100'"
        :style="`top: ${work.progressLabel ? 36 : 8}px; background: rgba(23, 25, 31, 0.72); border: 1px solid var(--stroke); color: ${favorited ? 'var(--theme-1)' : 'var(--text-2)'}`"
        :aria-label="favorited ? '取消收藏' : '收藏'"
        :title="favorited ? '取消收藏' : '收藏'"
        :disabled="favoriteBusy"
        @click="toggleFavorite"
      >
        <Heart :size="13" :fill="favorited ? 'currentColor' : 'none'" />
      </button>

      <div v-if="playing" class="absolute inset-x-0 bottom-0 h-[3px]" style="background: rgba(0, 0, 0, 0.35)">
        <div class="h-full" :style="{ width: progressWidth, background: 'var(--grad)' }"></div>
      </div>
    </div>

    <div class="mt-2.5">
      <h3 class="line-clamp-2 text-[13px] leading-snug" style="color: var(--text-1)" :title="work.title">
        {{ work.title }}
      </h3>
      <p class="mt-1 flex items-center gap-1.5 truncate text-[11px]" style="color: var(--text-3)">
        <span v-if="work.circle" class="truncate">{{ work.circle }}</span>
        <span v-if="work.durationSec">· {{ formatDuration(work.durationSec) }}</span>
      </p>
      <p
        v-if="ratingText || dlText || editionLabel"
        class="mt-1 flex items-center gap-2 text-[11px]"
        style="color: var(--text-3)"
      >
        <span v-if="ratingText" class="flex items-center gap-0.5" style="color: var(--theme-1)">
          ★ {{ ratingText }}
        </span>
        <span v-if="dlText" class="flex items-center gap-0.5">
          <Download :size="10" /> {{ dlText }}
        </span>
        <span
          v-if="editionLabel"
          class="rounded-full px-1.5 py-[1px] text-[10px]"
          style="background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)"
        >
          {{ editionLabel }}
        </span>
      </p>
      <p v-if="notice" class="mt-1 truncate text-[10.5px]" style="color: var(--theme-1)">{{ notice }}</p>
    </div>

    <div
      v-if="menuOpen"
      class="fixed z-40 w-[196px] overflow-hidden rounded-[10px] py-1"
      :style="`left: ${menuPos.x}px; top: ${menuPos.y}px; background: var(--bg-elev-2); border: 1px solid var(--stroke); box-shadow: 0 12px 32px rgba(0,0,0,0.5)`"
      @click.stop
    >
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[12px] transition-colors hover:brightness-125"
        style="color: var(--text-1)"
        @click="emit('play', work); closeMenu()"
      >
        <Play :size="13" /> 播放这部作品
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[12px] transition-colors hover:brightness-125 disabled:opacity-50"
        style="color: var(--text-1)"
        :disabled="busy"
        @click="addToQueue"
      >
        <ListPlus :size="13" /> 加入队列
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[12px]"
        style="color: var(--text-2)"
        @click="openPlaylistPicker"
      >
        <FolderPlus :size="13" /> 加入播放列表
      </button>
      <button
        v-if="removable"
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[12px] transition-colors hover:brightness-125"
        style="color: var(--text-1)"
        @click="emit('remove', work); closeMenu()"
      >
        <FolderMinus :size="13" /> {{ removeLabel }}
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[12px]"
        style="color: var(--text-2)"
        @click="notYet('下载')"
      >
        <Download :size="13" /> 下载
      </button>
      <div class="my-1 h-px" style="background: var(--stroke)"></div>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[12px]"
        style="color: var(--text-2)"
        @click="copyWorkNo"
      >
        <Copy :size="13" /> 复制 RJ 号
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[12px]"
        style="color: var(--text-2)"
        @click="openInBrowser"
      >
        <ExternalLink :size="13" /> 在浏览器打开
      </button>
    </div>
  </article>

  <PlaylistDialog
    :open="playlistOpen"
    :works="[work.numericId]"
    @close="playlistOpen = false"
    @saved="flash('已保存到播放列表')"
  />
</template>