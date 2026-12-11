<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import {
  X,
  ListMusic,
  Trash2,
  GripVertical,
  ArrowUp,
  ArrowDown,
  RotateCcw,
  PlusCircle,
  Play,
  ListPlus,
  CornerDownRight,
  ExternalLink,
} from "@lucide/vue";
import { useRouter } from "vue-router";
import { player as playerApi } from "../lib/api";
import { usePlayerStore } from "../stores/player";
import { useSettingsStore } from "../stores/settings";
import PlaylistDialog from "./ui/PlaylistDialog.vue";
import { userMessage } from "../lib/errors";

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const router = useRouter();
const store = usePlayerStore();
const settingsStore = useSettingsStore();

type QueueItem = { WorkID: string; WorkTitle: string; Title: string; Duration: number };
const queue = ref<QueueItem[]>([]);
const tab = ref<"upcoming" | "played">("upcoming");
const notice = ref("");
const busy = ref(false);
const confirmClear = ref(false);
const closeButtonRef = ref<HTMLButtonElement | null>(null);

async function refresh() {
  try {
    queue.value = await playerApi.queue();
  } catch {
    queue.value = [];
  }
}

function flash(message: string) {
  notice.value = message;
  window.setTimeout(() => {
    if (notice.value === message) notice.value = "";
  }, 2400);
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      tab.value = "upcoming";
      notice.value = "";
      confirmClear.value = false;
      void refresh();
      void nextTick(() => closeButtonRef.value?.focus());
    } else {
      window.removeEventListener("click", closeMenu);
    }
  },
);

watch(
  () => store.state.QueueIndex,
  () => {
    if (props.open) void refresh();
  },
);

watch(
  () => store.state.QueueLength,
  () => {
    if (props.open) void refresh();
  },
);

const currentIndex = computed(() => store.state.QueueIndex);
const current = computed<QueueItem | null>(() => queue.value[currentIndex.value] ?? null);

const played = computed(() => queue.value.slice(0, Math.max(0, currentIndex.value)));
const upcoming = computed(() => queue.value.slice(Math.max(0, currentIndex.value + 1)));

const visible = computed(() => (tab.value === "upcoming" ? upcoming.value : played.value));
const visibleOffset = computed(() => (tab.value === "upcoming" ? currentIndex.value + 1 : 0));

const total = computed(() => queue.value.reduce((sum, t) => sum + (t.Duration || 0), 0));

function mmss(sec: number) {
  const t = Math.round(sec || 0);
  return `${Math.floor(t / 60)}:${String(t % 60).padStart(2, "0")}`;
}

function numericOf(workId: string): number {
  return Number(String(workId || "").replace(/[^0-9]/g, "")) || 0;
}

async function playAt(offsetIndex: number) {
  const absolute = visibleOffset.value + offsetIndex;
  try {
    await playerApi.playIndex(absolute);
    await refresh();
  } catch (err) {
    flash(userMessage(err));
  }
}

async function removeAt(offsetIndex: number) {
  const absolute = visibleOffset.value + offsetIndex;
  if (queue.value.length === 1) {
    flash("队列只剩一轨，无法移除；可用「停止并清空」");
    return;
  }
  busy.value = true;
  try {
    const cur = await playerApi.removeFromQueue(absolute);
    await refresh();
    flash(`已移除该曲目，当前第 ${cur + 1} 轨`);
  } catch (err) {
    flash(userMessage(err));
  } finally {
    busy.value = false;
  }
}

const dragFrom = ref(-1);
const dragOver = ref(-1);
const dragging = ref(false);

function onDragStart(event: DragEvent, absoluteIndex: number) {
  dragFrom.value = absoluteIndex;
  dragging.value = true;
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", String(absoluteIndex));
  }
}

function onDragOver(event: DragEvent, absoluteIndex: number) {
  if (dragFrom.value < 0) return;
  event.preventDefault();
  if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
  dragOver.value = absoluteIndex;
}

function onDrop(event: DragEvent, absoluteIndex: number) {
  event.preventDefault();
  const from = dragFrom.value;
  dragFrom.value = -1;
  dragOver.value = -1;
  if (from < 0 || from === absoluteIndex) return;
  void moveTo(from, absoluteIndex);
}

function onDragEnd() {
  dragFrom.value = -1;
  dragOver.value = -1;
  if (dragging.value) window.setTimeout(() => (dragging.value = false), 120);
}

function guardClick(event: MouseEvent) {
  if (!dragging.value) return;
  event.stopPropagation();
  event.preventDefault();
}

async function moveTo(from: number, to: number) {
  if (from === to || busy.value) return;
  busy.value = true;
  try {
    await playerApi.moveInQueue(from, to);
    await refresh();
  } catch (err) {
    flash(userMessage(err));
  } finally {
    busy.value = false;
  }
}

async function moveAt(offsetIndex: number, delta: number) {
  const absolute = visibleOffset.value + offsetIndex;
  const target = absolute + delta;
  if (target < 0 || target >= queue.value.length) return;
  await moveTo(absolute, target);
}

async function clearUpcoming() {
  busy.value = true;
  confirmClear.value = false;
  try {
    const removed = await playerApi.clearUpcoming();
    await refresh();
    flash(removed > 0 ? `已清空 ${removed} 首待播放曲目` : "没有待播放曲目");
  } catch (err) {
    flash(userMessage(err));
  } finally {
    busy.value = false;
  }
}

async function stopAndClear() {
  busy.value = true;
  confirmClear.value = false;
  try {
    await playerApi.clearQueue();
    queue.value = [];
    flash("队列已清空，播放已停止");
  } catch (err) {
    flash(userMessage(err));
  } finally {
    busy.value = false;
  }
}

const currentNumericId = computed(() => numericOf(store.state.WorkID));

async function appendCurrentWork() {
  if (!currentNumericId.value) {
    flash("当前没有正在播放的作品");
    return;
  }
  busy.value = true;
  try {
    const size = await playerApi.appendQueue(settingsStore.value.baseUrl, currentNumericId.value);
    await refresh();
    flash(`已把《${store.state.WorkTitle || "当前作品"}》追加到队列，共 ${size} 轨`);
  } catch (err) {
    flash(userMessage(err));
  } finally {
    busy.value = false;
  }
}

async function replayAt(offsetIndex: number) {
  await playAt(offsetIndex);
}

const playlistOpen = ref(false);

const queueWorkIds = computed(() => {
  const ids: number[] = [];
  for (const item of queue.value) {
    const numeric = numericOf(item.WorkID);
    if (numeric && !ids.includes(numeric)) ids.push(numeric);
  }
  return ids;
});

function saveAsPlaylist() {
  if (!queueWorkIds.value.length) {
    flash("队列为空，无法保存");
    return;
  }
  playlistOpen.value = true;
}

const menu = ref<{ open: boolean; x: number; y: number; absolute: number }>({
  open: false,
  x: 0,
  y: 0,
  absolute: -1,
});

function openMenu(event: MouseEvent, absoluteIndex: number) {
  event.preventDefault();
  event.stopPropagation();
  menu.value = {
    open: true,
    x: Math.min(event.clientX, window.innerWidth - 200),
    y: Math.min(event.clientY, window.innerHeight - 215),
    absolute: absoluteIndex,
  };
  window.addEventListener("click", closeMenu);
}

function closeMenu() {
  if (menu.value.open) menu.value = { ...menu.value, open: false };
  window.removeEventListener("click", closeMenu);
}

async function menuPlay() {
  const index = menu.value.absolute;
  closeMenu();
  if (index < 0) return;
  try {
    await playerApi.playIndex(index);
    await refresh();
  } catch (err) {
    flash(userMessage(err));
  }
}

async function menuPlayNext() {
  const index = menu.value.absolute;
  closeMenu();
  if (index < 0) return;
  const target = Math.min(queue.value.length - 1, currentIndex.value + 1);
  if (index === target) {
    flash("该曲目已在下一首位置");
    return;
  }
  await moveTo(index, target);
  flash("已设为下一首播放");
}

async function menuMoveToEnd() {
  const index = menu.value.absolute;
  closeMenu();
  if (index < 0) return;
  const target = queue.value.length - 1;
  if (index === target) {
    flash("该曲目已在队尾");
    return;
  }
  await moveTo(index, target);
  flash("已移到队尾");
}

async function menuRemove() {
  const index = menu.value.absolute;
  closeMenu();
  if (index < 0) return;
  await removeAt(index - visibleOffset.value);
}

function menuOpenWork() {
  const index = menu.value.absolute;
  closeMenu();
  if (index < 0) return;
  const numeric = numericOf(queue.value[index]?.WorkID || "");
  if (!numeric) {
    flash("该曲目没有关联作品编号");
    return;
  }
  router.push(`/work/${numeric}`);
  emit("close");
}

onBeforeUnmount(() => window.removeEventListener("click", closeMenu));
</script>

<template>
  <div v-if="open" class="fixed inset-0 z-30" @click.self="emit('close')">
    <div class="absolute inset-0" style="background: rgba(23, 25, 31, 0.5)"></div>
    <aside
      class="absolute bottom-0 right-0 top-0 flex w-[380px] flex-col"
      style="background: var(--bg-elev-1); border-left: 1px solid var(--stroke)"
      role="dialog"
      aria-modal="true"
      aria-label="播放队列"
    >
      <header class="flex items-center gap-2 px-4 py-3" style="border-bottom: 1px solid var(--stroke)">
        <ListMusic :size="16" style="color: var(--text-2)" />
        <span class="text-[13px]" style="color: var(--text-1)">播放队列</span>
        <span class="text-[11px] tabular-nums" style="color: var(--text-3)">
          {{ queue.length }} 轨 · {{ mmss(total) }}
        </span>
        <span class="flex-1"></span>
        <button
          ref="closeButtonRef"
          type="button"
          class="p-1"
          style="color: var(--text-2)"
          aria-label="关闭播放队列"
          @click="emit('close')"
        >
          <X :size="15" />
        </button>
      </header>

      <div v-if="current" class="shrink-0 px-3 py-2" style="border-bottom: 1px solid var(--stroke)">
        <p class="mb-1 text-[10.5px] tracking-wide" style="color: var(--text-3)">正在播放</p>
        <div
          class="flex items-center gap-2 rounded-[8px] px-2 py-1.5"
          style="background: rgba(146, 119, 232, 0.1); border: 1px solid rgba(146, 119, 232, 0.28)"
        >
          <span class="flex h-3 shrink-0 items-end gap-[2px]" aria-hidden="true">
            <span class="w-[2px] animate-pulse rounded-sm" style="height: 100%; background: var(--theme-1)"></span>
            <span
              class="w-[2px] animate-pulse rounded-sm"
              style="height: 60%; background: var(--theme-1); animation-delay: 200ms"
            ></span>
            <span
              class="w-[2px] animate-pulse rounded-sm"
              style="height: 85%; background: var(--theme-1); animation-delay: 400ms"
            ></span>
          </span>
          <div class="min-w-0 flex-1">
            <p class="truncate text-[12.5px]" style="color: var(--theme-1)">
              {{ current.Title || store.state.TrackTitle || "未在播放" }}
            </p>
            <p class="truncate text-[10.5px]" style="color: var(--text-3)">{{ current.WorkTitle }}</p>
          </div>
          <span class="shrink-0 text-[10.5px] tabular-nums" style="color: var(--text-3)">
            {{ mmss(current.Duration) }}
          </span>
        </div>
      </div>

      <div class="flex shrink-0 items-center gap-1 px-4 py-2">
        <button
          type="button"
          class="rounded-full px-2.5 py-1 text-[11.5px]"
          :style="
            tab === 'upcoming'
              ? 'background: rgba(146,119,232,0.12); color: var(--theme-1)'
              : 'color: var(--text-3)'
          "
          @click="tab = 'upcoming'"
        >
          接下来 {{ upcoming.length }}
        </button>
        <button
          type="button"
          class="rounded-full px-2.5 py-1 text-[11.5px]"
          :style="
            tab === 'played'
              ? 'background: rgba(146,119,232,0.12); color: var(--theme-1)'
              : 'color: var(--text-3)'
          "
          @click="tab = 'played'"
        >
          已播放 {{ played.length }}
        </button>
        <span class="flex-1"></span>
        <template v-if="confirmClear">
          <button
            type="button"
            class="rounded-full px-2 py-1 text-[11px] disabled:opacity-50"
            style="color: var(--err)"
            :disabled="busy"
            @click="clearUpcoming"
          >
            确认清空待播放
          </button>
          <button
            type="button"
            class="rounded-full px-2 py-1 text-[11px]"
            style="color: var(--text-3)"
            @click="confirmClear = false"
          >
            取消
          </button>
        </template>
        <button
          v-else
          type="button"
          class="rounded-full px-2 py-1 text-[11px] disabled:opacity-50"
          style="color: var(--text-3)"
          :disabled="busy || upcoming.length === 0"
          title="只清空后续待播放曲目，当前音轨继续播放"
          @click="confirmClear = true"
        >
          清空待播放
        </button>
      </div>

      <p v-if="notice" class="px-4 pb-1 text-[11px]" style="color: var(--text-3)">{{ notice }}</p>

      <div class="min-h-0 flex-1 overflow-y-auto pb-2">
        <div v-if="queue.length === 0" class="flex flex-col items-center gap-2 px-4 py-6 text-center">
          <p class="text-[12px]" style="color: var(--text-3)">队列为空，先去发现页挑一部作品。</p>
          <button
            type="button"
            class="rounded-full px-3 py-1 text-[12px]"
            style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
            @click="router.push('/discover')"
          >
            去发现作品
          </button>
        </div>
        <p
          v-else-if="visible.length === 0"
          class="px-4 py-6 text-center text-[12px]"
          style="color: var(--text-3)"
        >
          {{ tab === "played" ? "还没有已播放的曲目。" : "后面没有曲目了，本轨结束后进入空闲。" }}
        </p>
        <div
          v-for="(item, i) in visible"
          :key="`${item.WorkID}-${visibleOffset + i}`"
          class="group flex items-center gap-1.5 px-2 py-1"
          :draggable="!busy && tab === 'upcoming'"
          :style="
            dragOver === visibleOffset + i
              ? 'outline: 1px dashed var(--theme-1); outline-offset: -1px'
              : ''
          "
          @dragstart="tab === 'upcoming' && onDragStart($event, visibleOffset + i)"
          @dragover="tab === 'upcoming' && onDragOver($event, visibleOffset + i)"
          @drop="tab === 'upcoming' && onDrop($event, visibleOffset + i)"
          @dragend="onDragEnd()"
          @click.capture="guardClick"
          @contextmenu="openMenu($event, visibleOffset + i)"
        >
          <GripVertical
            :size="13"
            class="shrink-0 opacity-40"
            :class="tab === 'upcoming' ? 'cursor-grab active:cursor-grabbing' : 'opacity-20'"
            style="color: var(--text-3)"
          />
          <button
            type="button"
            class="flex min-w-0 flex-1 items-center gap-2 rounded-[6px] px-1.5 py-1 text-left"
            @click="playAt(i)"
          >
            <span class="w-5 shrink-0 text-[10.5px] tabular-nums" style="color: var(--text-3)">
              {{ String(visibleOffset + i + 1).padStart(2, "0") }}
            </span>
            <span class="min-w-0 flex-1">
              <span class="block truncate text-[12.5px]" style="color: var(--text-2)">{{ item.Title }}</span>
              <span class="block truncate text-[10px]" style="color: var(--text-3)">{{ item.WorkTitle }}</span>
            </span>
            <span class="shrink-0 text-[10.5px] tabular-nums" style="color: var(--text-3)">
              {{ mmss(item.Duration) }}
            </span>
          </button>
          <div class="flex shrink-0 items-center gap-0.5 opacity-0 transition-opacity group-hover:opacity-100">
            <button
              type="button"
              class="rounded p-1 disabled:opacity-30"
              style="color: var(--text-3)"
              aria-label="上移"
              :disabled="busy || visibleOffset + i === 0"
              @click="moveAt(i, -1)"
            >
              <ArrowUp :size="12" />
            </button>
            <button
              type="button"
              class="rounded p-1 disabled:opacity-30"
              style="color: var(--text-3)"
              aria-label="下移"
              :disabled="busy || visibleOffset + i >= queue.length - 1"
              @click="moveAt(i, 1)"
            >
              <ArrowDown :size="12" />
            </button>
            <button
              v-if="tab === 'played'"
              type="button"
              class="rounded p-1"
              style="color: var(--text-3)"
              aria-label="重播该轨"
              title="重播该轨"
              @click="replayAt(i)"
            >
              <RotateCcw :size="12" />
            </button>
            <button
              type="button"
              class="rounded p-1"
              style="color: var(--text-3)"
              aria-label="移除"
              :disabled="busy"
              @click="removeAt(i)"
            >
              <Trash2 :size="12" />
            </button>
          </div>
        </div>
      </div>

      <footer class="shrink-0 px-4 py-3" style="border-top: 1px solid var(--stroke)">
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="flex flex-1 items-center justify-center gap-1.5 rounded-full py-1.5 text-[12px] disabled:opacity-50"
            style="background: var(--bg-elev-2); color: var(--text-2)"
            :disabled="busy || !currentNumericId"
            @click="appendCurrentWork"
          >
            <PlusCircle :size="13" /> 追加当前作品
          </button>
          <button
            type="button"
            class="flex flex-1 items-center justify-center gap-1.5 rounded-full py-1.5 text-[12px] disabled:opacity-50"
            style="background: var(--bg-elev-2); color: var(--text-2)"
            :disabled="queue.length === 0"
            @click="saveAsPlaylist"
          >
            保存为播放列表
          </button>
          <button
            type="button"
            class="flex items-center justify-center gap-1 rounded-full px-3 py-1.5 text-[12px] disabled:opacity-50"
            style="background: var(--bg-elev-2); color: var(--err)"
            :disabled="busy || queue.length === 0"
            title="停止播放并清空整个队列"
            @click="stopAndClear"
          >
            停止并清空
          </button>
        </div>
      </footer>
    </aside>

    <div
      v-if="menu.open"
      class="fixed z-40 w-[184px] rounded-[8px] py-1 text-[12px]"
      style="background: var(--bg-elev-2); border: 1px solid var(--stroke); box-shadow: 0 12px 28px rgba(0,0,0,0.4)"
      :style="{ left: menu.x + 'px', top: menu.y + 'px' }"
      @click.stop
    >
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-2)"
        @click="menuPlay"
      >
        <Play :size="13" /> 播放
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-2)"
        @click="menuPlayNext"
      >
        <ListPlus :size="13" /> 下一首播放
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-2)"
        @click="menuMoveToEnd"
      >
        <CornerDownRight :size="13" /> 移到队尾
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-2)"
        @click="menuRemove"
      >
        <Trash2 :size="13" /> 从队列移除
      </button>
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-left hover:bg-[var(--bg-elev-1)]"
        style="color: var(--text-2)"
        @click="menuOpenWork"
      >
        <ExternalLink :size="13" /> 查看所属作品
      </button>
    </div>

    <PlaylistDialog
      :open="playlistOpen"
      :works="queueWorkIds"
      @close="playlistOpen = false"
      @saved="flash('已保存到播放列表')"
    />
  </div>
</template>