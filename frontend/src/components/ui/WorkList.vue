<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { Play, Pause, Subtitles, Clock3 } from "@lucide/vue";
import type { Work } from "../../lib/types";
import { formatDuration } from "../../lib/format";

const props = withDefaults(
  defineProps<{
    works: Work[];
    currentId?: string;
    playing?: boolean;
    progress?: number;
  }>(),
  { currentId: "", playing: false, progress: 0 },
);

const emit = defineEmits<{ play: [Work]; open: [Work] }>();

const RENDER_STEP = 60;
const renderLimit = ref(RENDER_STEP);
const sentinel = ref<HTMLElement | null>(null);
let observer: IntersectionObserver | null = null;

const renderedWorks = computed(() => props.works.slice(0, renderLimit.value));
const hasHidden = computed(() => props.works.length > renderLimit.value);

watch(
  () => props.works,
  (next, prev) => {
    if (!next.length) {
      renderLimit.value = RENDER_STEP;
      return;
    }
    if (!prev || prev[0]?.id !== next[0]?.id) {
      renderLimit.value = RENDER_STEP;
      return;
    }
    if (next.length < renderLimit.value) renderLimit.value = Math.max(RENDER_STEP, next.length);
  },
  { immediate: true },
);

function setupObserver() {
  observer?.disconnect();
  observer = null;
  if (!sentinel.value || typeof IntersectionObserver === "undefined") return;
  observer = new IntersectionObserver(
    (entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return;
      renderLimit.value = Math.min(props.works.length, renderLimit.value + RENDER_STEP);
    },
    { rootMargin: "600px 0px" },
  );
  observer.observe(sentinel.value);
}

onMounted(setupObserver);
onUnmounted(() => {
  observer?.disconnect();
  observer = null;
});

watch(hasHidden, () => {
  if (hasHidden.value) setupObserver();
});
</script>

<template>
  <div class="flex flex-col gap-1">
    <div
      v-for="work in renderedWorks"
      :key="work.id"
      role="button"
      tabindex="0"
      class="group flex cursor-pointer items-center gap-3 rounded-[10px] px-3 py-2 transition-colors"
      style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
      :style="currentId === work.id ? 'border-color: var(--theme-1)' : ''"
      @click="emit('open', work)"
      @keydown.enter.prevent="emit('play', work)"
    >
      <button
        type="button"
        class="flex h-9 w-9 shrink-0 items-center justify-center rounded-full transition-colors"
        style="background: var(--bg-elev-2); color: var(--text-2)"
        aria-label="播放"
        @click.stop="emit('play', work)"
      >
        <Pause
          v-if="currentId === work.id && playing"
          :size="13"
          fill="currentColor"
          style="color: var(--theme-1)"
        />
        <Play v-else :size="13" fill="currentColor" />
      </button>

      <div class="h-11 w-11 shrink-0 overflow-hidden rounded-[7px]" style="background: var(--bg-elev-2)">
        <img v-if="work.coverUrl" :src="work.coverUrl" alt="" class="h-full w-full object-cover" loading="lazy" />
      </div>

      <div class="min-w-0 flex-1">
        <p class="truncate text-[13px]" style="color: var(--text-1)">{{ work.title }}</p>
        <p class="mt-0.5 flex items-center gap-2 truncate text-[11px]" style="color: var(--text-3)">
          <span v-if="work.circle" class="truncate">{{ work.circle }}</span>
          <span v-if="work.vas.length" class="truncate">{{ work.vas.slice(0, 2).join(" / ") }}</span>
        </p>
      </div>

      <span v-if="work.hasSubtitle" class="shrink-0" style="color: var(--text-3)" aria-label="含字幕">
        <Subtitles :size="13" />
      </span>
      <span v-if="work.rating" class="shrink-0 text-[11px] tabular-nums" style="color: var(--text-3)">
        ★ {{ work.rating.toFixed(1) }}
      </span>
      <span class="flex w-14 shrink-0 items-center justify-end gap-1 text-[11px] tabular-nums" style="color: var(--text-3)">
        <Clock3 :size="11" />
        {{ formatDuration(work.durationSec) }}
      </span>
    </div>
    <div v-if="hasHidden" ref="sentinel" class="flex justify-center py-2" aria-hidden="true">
      <span class="text-[11.5px]" style="color: var(--text-3)">
        已显示 {{ renderedWorks.length }} / {{ props.works.length }}
      </span>
    </div>
  </div>
</template>