<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { Play, Pause, ListPlus, Subtitles, MoreHorizontal, CornerDownRight, Copy, Captions, Download } from "@lucide/vue";
import type { Track } from "../../lib/types";
import { formatBytes, formatDuration } from "../../lib/format";

const props = defineProps<{
  track: Track;
  index: number;
  active?: boolean;
  selected?: boolean;
  playing?: boolean;
}>();
const emit = defineEmits<{
  play: [number];
  queue: [number];
  next: [number];
  select: [number];
  subtitle: [number];
  download: [number];
}>();

const number = computed(() => String(props.index + 1).padStart(2, "0"));
const hasSubtitle = computed(() => Boolean(props.track.subtitleUrl));
const canDownload = computed(() => Boolean(props.track.downloadUrl));
const formatLabel = computed(() => {
  const clean = props.track.mediaUrl.split("?")[0];
  const ext = clean.slice(clean.lastIndexOf(".") + 1).toLowerCase();
  return ext && ext.length <= 4 ? ext.toUpperCase() : "";
});

const menuOpen = ref(false);
const menuX = ref(0);
const menuY = ref(0);
const copied = ref(false);

function openMenu(event: MouseEvent) {
  event.preventDefault();
  event.stopPropagation();
  emit("select", props.index);
  menuOpen.value = true;
  menuX.value = Math.min(event.clientX, window.innerWidth - 190);
  menuY.value = Math.min(event.clientY, window.innerHeight - 190);
}

function closeMenu() {
  menuOpen.value = false;
}

function pick(action: "play" | "queue" | "next" | "subtitle" | "download" | "copy") {
  closeMenu();
  if (action === "play") emit("play", props.index);
  else if (action === "queue") emit("queue", props.index);
  else if (action === "next") emit("next", props.index);
  else if (action === "subtitle") emit("subtitle", props.index);
  else if (action === "download") emit("download", props.index);
  else void copyName();
}

async function copyName() {
  try {
    await navigator.clipboard.writeText(props.track.title);
    copied.value = true;
    window.setTimeout(() => (copied.value = false), 1600);
  } catch {
    copied.value = false;
  }
}

onMounted(() => window.addEventListener("click", closeMenu));
onBeforeUnmount(() => window.removeEventListener("click", closeMenu));
</script>

<template>
  <div
    role="button"
    tabindex="0"
    class="group flex cursor-pointer items-center gap-3 rounded-lg px-3 py-2 transition-colors hover:bg-[var(--bg-elev-1)]"
    :style="active || selected ? 'background: var(--bg-elev-2)' : ''"
    :aria-selected="Boolean(selected)"
    @click="emit('select', index)"
    @dblclick.prevent="emit('play', index)"
    @keydown.enter.prevent="emit('play', index)"
    @contextmenu="openMenu"
  >
    <span class="flex w-6 shrink-0 items-center justify-center">
      <span v-if="active && playing" class="flex h-3 items-end gap-[2px]" aria-hidden="true">
        <span class="w-[2px] animate-pulse rounded-sm" style="height: 100%; background: var(--theme-1)"></span>
        <span class="w-[2px] animate-pulse rounded-sm" style="height: 60%; background: var(--theme-1); animation-delay: 200ms"></span>
        <span class="w-[2px] animate-pulse rounded-sm" style="height: 85%; background: var(--theme-1); animation-delay: 400ms"></span>
      </span>
      <Pause v-else-if="active" :size="13" style="color: var(--theme-1)" />
      <template v-else>
        <span class="text-[11px] tabular-nums group-hover:hidden" style="color: var(--text-3)">
          {{ number }}
        </span>
        <button
          type="button"
          class="hidden items-center justify-center group-hover:flex"
          :aria-label="`播放 ${track.title}`"
          title="播放"
          @click.stop="emit('play', index)"
        >
          <Play :size="13" style="color: var(--text-2)" />
        </button>
      </template>
    </span>

    <span
      class="min-w-0 flex-1 truncate text-[13px]"
      :style="active ? 'color: var(--theme-1)' : 'color: var(--text-1)'"
      :title="track.title"
    >
      {{ track.title }}
    </span>

    <span
      v-if="copied"
      class="shrink-0 rounded px-1.5 py-0.5 text-[10px]"
      style="background: rgba(146, 119, 232, 0.12); color: var(--theme-1)"
    >
      已复制
    </span>

    <span
      v-if="formatLabel"
      class="shrink-0 rounded px-1.5 py-0.5 text-[10px] tabular-nums"
      style="background: var(--bg-elev-1); color: var(--text-3)"
      :title="`音频格式：${formatLabel}`"
    >
      {{ formatLabel }}
    </span>

    <span
      v-if="track.variant === 'lossless'"
      class="shrink-0 rounded px-1.5 py-0.5 text-[10px]"
      style="background: var(--bg-elev-1); color: var(--text-3)"
    >
      LOSSLESS
    </span>

    <span
      v-if="hasSubtitle"
      class="shrink-0 rounded px-1.5 py-0.5"
      style="background: rgba(146, 119, 232, 0.1); color: var(--theme-1)"
      title="含字幕"
    >
      <Subtitles :size="10" />
    </span>

    <button
      type="button"
      class="shrink-0 rounded p-1 opacity-0 transition-opacity hover:opacity-100 group-hover:opacity-100"
      style="color: var(--text-3)"
      aria-label="加入队列"
      title="加入队列"
      @click.stop="emit('queue', index)"
    >
      <ListPlus :size="13" />
    </button>

    <button
      type="button"
      class="shrink-0 rounded p-1 opacity-0 transition-opacity hover:opacity-100 group-hover:opacity-100"
      style="color: var(--text-3)"
      aria-label="更多操作"
      aria-haspopup="menu"
      :aria-expanded="menuOpen"
      title="更多操作"
      @click.stop="openMenu($event)"
    >
      <MoreHorizontal :size="13" />
    </button>

    <span class="w-12 shrink-0 text-right text-[11px] tabular-nums" style="color: var(--text-3)">
      {{ formatDuration(track.durationSec) }}
    </span>
    <span class="w-14 shrink-0 text-right text-[11px] tabular-nums" style="color: var(--text-3)">
      {{ formatBytes(track.size) }}
    </span>
  </div>

  <Teleport to="body">
    <div
      v-if="menuOpen"
      class="fixed z-[60] w-[176px] overflow-hidden rounded-[10px] py-1 text-[12.5px]"
      :style="`left: ${menuX}px; top: ${menuY}px; background: var(--bg-elev-2); border: 1px solid var(--stroke); box-shadow: 0 12px 32px rgba(0,0,0,0.45)`"
      role="menu"
      @click.stop
    >
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-1)"
        role="menuitem"
        @click="pick('play')"
      >
        <Play :size="13" style="color: var(--text-3)" /> 播放
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-1)"
        role="menuitem"
        @click="pick('queue')"
      >
        <ListPlus :size="13" style="color: var(--text-3)" /> 添加到队列
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-1)"
        role="menuitem"
        @click="pick('next')"
      >
        <CornerDownRight :size="13" style="color: var(--text-3)" /> 下一首播放
      </button>
      <button
        v-if="hasSubtitle"
        type="button"
        class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-1)"
        role="menuitem"
        @click="pick('subtitle')"
      >
        <Captions :size="13" style="color: var(--text-3)" /> 查看字幕
      </button>
      <button
        v-if="canDownload"
        type="button"
        class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-1)"
        role="menuitem"
        @click="pick('download')"
      >
        <Download :size="13" style="color: var(--text-3)" /> 下载到本地
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-1)"
        role="menuitem"
        @click="pick('copy')"
      >
        <Copy :size="13" style="color: var(--text-3)" /> 复制名称
      </button>
    </div>
  </Teleport>
</template>
