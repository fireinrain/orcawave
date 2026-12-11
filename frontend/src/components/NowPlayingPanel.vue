<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { ChevronRight, ListMusic, Subtitles } from "@lucide/vue";
import { player as playerApi } from "../lib/api";
import { usePlayerStore } from "../stores/player";
import { formatDuration } from "../lib/format";
import { cueAt, parseSubtitles, type SubtitleCue } from "../lib/subtitle";
import { userMessage } from "../lib/errors";

const emit = defineEmits<{ close: [] }>();

const store = usePlayerStore();

type QueueItem = { WorkID: string; WorkTitle: string; Title: string; Duration: number };
const queue = ref<QueueItem[]>([]);

async function refreshQueue() {
  try {
    queue.value = await playerApi.queue();
  } catch {
    queue.value = [];
  }
}

watch(() => store.state.QueueLength, () => void refreshQueue(), { immediate: true });
watch(() => store.state.WorkID, () => void refreshQueue());

const hasTrack = computed(() => store.state.StreamURL !== "");

const progress = computed(() => {
  const duration = store.state.Duration;
  if (!duration || duration <= 0) return 0;
  return Math.min(100, Math.max(0, (store.state.Position / duration) * 100));
});

const cues = ref<SubtitleCue[]>([]);
const subtitleLoading = ref(false);
const subtitleError = ref("");
let subtitleToken = 0;

async function loadSubtitles(url: string) {
  subtitleToken += 1;
  const token = subtitleToken;
  cues.value = [];
  subtitleError.value = "";
  if (!url) return;
  subtitleLoading.value = true;
  try {
    const res = await fetch(url, { cache: "force-cache" });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const text = await res.text();
    if (token !== subtitleToken) return;
    cues.value = parseSubtitles(text);
    if (!cues.value.length) subtitleError.value = "字幕格式无法解析";
  } catch (err) {
    if (token !== subtitleToken) return;
    subtitleError.value = userMessage(err);
  } finally {
    if (token === subtitleToken) subtitleLoading.value = false;
  }
}

watch(() => store.state.SubtitleURL, (url) => void loadSubtitles(url), { immediate: true });

const currentCue = computed(() => cueAt(cues.value, store.state.Position));
const hasSubtitle = computed(() => store.state.SubtitleURL !== "");

function selectTrack(index: number) {
  void playerApi.playIndex(index);
}
</script>

<template>
  <aside
    class="flex h-full w-[280px] shrink-0 flex-col max-[1180px]:w-[236px] max-[980px]:hidden"
    style="border-left: 1px solid var(--stroke); background: rgba(255, 255, 255, 0.015)"
  >
    <header class="flex h-10 shrink-0 items-center gap-2 px-4" style="border-bottom: 1px solid var(--stroke)">
      <ListMusic :size="14" style="color: var(--text-2)" />
      <span class="flex-1 text-[12.5px]" style="color: var(--text-2)">正在播放</span>
      <button
        type="button"
        class="rounded p-1"
        style="color: var(--text-3)"
        aria-label="收起侧栏"
        @click="emit('close')"
      >
        <ChevronRight :size="15" />
      </button>
    </header>

    <div v-if="!hasTrack" class="flex flex-1 items-center justify-center px-6 text-center">
      <p class="text-[12px] leading-relaxed" style="color: var(--text-3)">
        还没有在播放的作品。<br />在发现页点按封面，或从作品详情页播放。
      </p>
    </div>

    <template v-else>
      <div class="shrink-0 px-4 pt-4">
        <div
          class="aspect-square w-full overflow-hidden rounded-[12px]"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
        >
          <img
            v-if="store.state.CoverURL"
            :src="store.state.CoverURL"
            alt=""
            class="h-full w-full object-cover"
          />
        </div>

        <p class="mt-3 line-clamp-2 text-[13px] leading-snug" style="color: var(--text-1)" :title="store.state.WorkTitle">
          {{ store.state.WorkTitle || "未命名作品" }}
        </p>
        <p class="mt-1 truncate text-[11.5px]" style="color: var(--text-3)">
          {{ store.state.TrackTitle || "未选择曲目" }}
        </p>

        <div class="mt-3 flex items-center gap-2">
          <span class="w-9 shrink-0 text-[10.5px] tabular-nums" style="color: var(--text-3)">
            {{ formatDuration(store.state.Position) }}
          </span>
          <div class="h-[3px] flex-1 overflow-hidden rounded-full" style="background: var(--bg-elev-2)">
            <div class="h-full" :style="{ width: progress + '%', background: 'var(--grad)' }"></div>
          </div>
          <span class="w-9 shrink-0 text-[10.5px] tabular-nums" style="color: var(--text-3)">
            {{ formatDuration(store.state.Duration) }}
          </span>
        </div>
      </div>

      <div class="mt-4 flex min-h-0 flex-1 flex-col">
        <div class="flex shrink-0 items-center justify-between px-4">
          <span class="text-[11.5px]" style="color: var(--text-3)">曲目</span>
          <span class="text-[11px] tabular-nums" style="color: var(--text-3)">
            {{ queue.length }} 轨
          </span>
        </div>

        <div class="mt-1 min-h-0 flex-1 overflow-y-auto px-2 pb-2">
          <button
            v-for="(item, i) in queue"
            :key="`${item.WorkID}-${i}`"
            type="button"
            class="flex w-full items-center gap-2 rounded-[7px] px-2 py-1.5 text-left transition-colors"
            :style="i === store.state.QueueIndex ? 'background: var(--bg-elev-2)' : ''"
            @click="selectTrack(i)"
          >
            <span class="w-4 shrink-0 text-[10.5px] tabular-nums" style="color: var(--text-3)">
              {{ String(i + 1).padStart(2, "0") }}
            </span>
            <span
              class="min-w-0 flex-1 truncate text-[12px]"
              :style="i === store.state.QueueIndex ? 'color: var(--theme-1)' : 'color: var(--text-2)'"
            >
              {{ item.Title }}
            </span>
            <span class="shrink-0 text-[10.5px] tabular-nums" style="color: var(--text-3)">
              {{ formatDuration(item.Duration) }}
            </span>
          </button>
        </div>
      </div>

      <div v-if="hasSubtitle" class="shrink-0 px-4 pb-4 pt-2" style="border-top: 1px solid var(--stroke)">
        <div class="flex items-center gap-1.5">
          <Subtitles :size="12" style="color: var(--text-3)" />
          <span class="text-[11px]" style="color: var(--text-3)">字幕预览</span>
        </div>
        <p
          v-if="currentCue"
          class="mt-1.5 line-clamp-4 whitespace-pre-line text-[11.5px] leading-relaxed"
          style="color: var(--text-2)"
        >
          {{ currentCue.text }}
        </p>
        <p v-else-if="subtitleError" class="mt-1.5 text-[11px]" style="color: var(--err)">
          {{ subtitleError }}
        </p>
        <p v-else-if="subtitleLoading" class="mt-1.5 text-[11px]" style="color: var(--text-3)">字幕加载中…</p>
        <p v-else class="mt-1.5 text-[11px]" style="color: var(--text-3)">当前时间点暂无字幕</p>
      </div>
    </template>
  </aside>
</template>