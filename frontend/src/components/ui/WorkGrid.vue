<script setup lang="ts">
import WorkCard from "./WorkCard.vue";
import SkeletonCard from "./SkeletonCard.vue";
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { GripVertical } from "@lucide/vue";
import type { Work } from "../../lib/types";

const props = withDefaults(
  defineProps<{
    works: Work[];
    loading?: boolean;
    skeletonCount?: number;
    currentId?: string;
    progress?: number;
    removable?: boolean;
    sortable?: boolean;
    mode?: "grid" | "compact" | "list";
  }>(),
  {
    loading: false,
    skeletonCount: 12,
    currentId: "",
    progress: 0,
    removable: false,
    sortable: false,
    mode: "grid",
  },
);

const emit = defineEmits<{ play: [Work]; open: [Work]; remove: [Work]; reorder: [number, number] }>();

const RENDER_STEP = 60;
const renderLimit = ref(RENDER_STEP);
const sentinel = ref<HTMLElement | null>(null);
let sentinelObserver: IntersectionObserver | null = null;

const renderedWorks = computed(() => props.works.slice(0, renderLimit.value));
const hasHidden = computed(() => props.works.length > renderLimit.value);

watch(
  () => props.works,
  (next, prev) => {
    if (!next.length) {
      renderLimit.value = RENDER_STEP;
      return;
    }
    const nextKey = next[0]?.id;
    const prevKey = prev?.[0]?.id;
    if (!prev || prevKey !== nextKey) {
      renderLimit.value = RENDER_STEP;
      return;
    }
    if (next.length < renderLimit.value) {
      renderLimit.value = Math.max(RENDER_STEP, next.length);
    }
  },
  { immediate: true },
);

function loadMoreChunk() {
  if (!hasHidden.value) return;
  renderLimit.value = Math.min(props.works.length, renderLimit.value + RENDER_STEP);
}

function setupSentinel() {
  sentinelObserver?.disconnect();
  sentinelObserver = null;
  if (!sentinel.value || typeof IntersectionObserver === "undefined") return;
  sentinelObserver = new IntersectionObserver(
    (entries) => {
      if (entries.some((entry) => entry.isIntersecting)) loadMoreChunk();
    },
    { rootMargin: "600px 0px" },
  );
  sentinelObserver.observe(sentinel.value);
}

onMounted(() => {
  syncColumns();
  window.addEventListener("resize", syncColumns);
  setupSentinel();
});
onUnmounted(() => {
  window.removeEventListener("resize", syncColumns);
  sentinelObserver?.disconnect();
  sentinelObserver = null;
});

watch(hasHidden, () => {
  if (hasHidden.value) setupSentinel();
});

const dragIndex = ref(-1);
const overIndex = ref(-1);
const dragging = ref(false);

function onDragStart(event: DragEvent, index: number) {
  dragIndex.value = index;
  dragging.value = true;
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", String(index));
  }
}

function onDragOver(event: DragEvent, index: number) {
  if (dragIndex.value < 0) return;
  event.preventDefault();
  if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
  overIndex.value = index;
}

function onDragLeave(index: number) {
  if (overIndex.value === index) overIndex.value = -1;
}

function onDrop(event: DragEvent, index: number) {
  event.preventDefault();
  const from = dragIndex.value;
  dragIndex.value = -1;
  overIndex.value = -1;
  if (from < 0 || from === index) return;
  emit("reorder", from, index);
}

function onDragEnd() {
  dragIndex.value = -1;
  overIndex.value = -1;
  if (dragging.value) window.setTimeout(() => (dragging.value = false), 120);
}

function onCaptureClick(event: MouseEvent) {
  if (!dragging.value) return;
  event.stopPropagation();
  event.preventDefault();
}

// 规格书 §5.3：发现页网格列数按窗口宽度分档，封面固定 1:1 避免错位
const columnCount = ref(4);

function syncColumns() {
  const w = window.innerWidth;
  if (w >= 1280) columnCount.value = 5;
  else if (w >= 1080) columnCount.value = 4;
  else columnCount.value = 3;
}

</script>

<template>
  <div
    class="grid gap-x-4"
    :style="
      mode === 'list'
        ? 'grid-template-columns: 1fr; row-gap: 2px'
        : mode === 'compact'
          ? 'grid-template-columns: repeat(auto-fill, minmax(140px, 1fr)); row-gap: calc(var(--row-gap, 6px) + 8px)'
          : `grid-template-columns: repeat(${columnCount}, minmax(0, 1fr)); row-gap: calc(var(--row-gap, 6px) + 16px)`
    "
  >
    <template v-if="loading">
      <SkeletonCard v-for="n in skeletonCount" :key="n" />
    </template>
    <div
      v-for="(work, index) in renderedWorks"
      v-else
      :key="work.id"
      :draggable="sortable"
      class="relative"
      :class="sortable ? 'cursor-grab select-none active:cursor-grabbing' : ''"
      :style="
        sortable && overIndex === index && dragIndex >= 0
          ? 'outline: 1px dashed var(--theme-1); outline-offset: 4px; border-radius: 12px'
          : ''
      "
      @dragstart="sortable && onDragStart($event, index)"
      @dragover="sortable && onDragOver($event, index)"
      @dragleave="sortable && onDragLeave(index)"
      @drop="sortable && onDrop($event, index)"
      @dragend="sortable && onDragEnd()"
      @click.capture="sortable && onCaptureClick($event)"
      @dblclick.capture="sortable && onCaptureClick($event)"
    >
      <span
        v-if="sortable"
        class="absolute right-1.5 top-1.5 z-10 flex items-center gap-0.5 rounded-full px-1.5 py-0.5 text-[10px]"
        style="background: rgba(23, 25, 31, 0.72); border: 1px solid var(--stroke); color: var(--text-2)"
      >
        <GripVertical :size="10" /> {{ index + 1 }}
      </span>
      <WorkCard
        :work="work"
        :playing="currentId === work.id"
        :progress="currentId === work.id ? progress : 0"
        :removable="removable"
        @play="emit('play', $event)"
        @open="emit('open', $event)"
        @remove="emit('remove', $event)"
      />
    </div>
    <div
      v-if="!loading && hasHidden"
      ref="sentinel"
      class="col-span-full flex justify-center py-3"
      aria-hidden="true"
    >
      <span class="text-[11.5px]" style="color: var(--text-3)">
        已显示 {{ renderedWorks.length }} / {{ props.works.length }}，滚动继续加载
      </span>
    </div>
  </div>
</template>