<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { Events } from "@wailsio/runtime";
import {
  HardDriveDownload,
  Download,
  CheckCircle2,
  AlertTriangle,
  Pause,
  Play,
  X,
  RotateCcw,
  FolderOpen,
  Trash2,
  Clock3,
  FolderDown,
} from "@lucide/vue";
import EmptyState from "../components/ui/EmptyState.vue";
import ErrorState from "../components/ui/ErrorState.vue";
import { downloads } from "../lib/api";
import { formatBytes, formatRelativeTime } from "../lib/format";
import type { DownloadTab, DownloadTask, OfflineWork } from "../lib/types";
import { userMessage, errorAction, navigateErrorTarget } from "../lib/errors";
import { offline as isOffline, offlineEmpty } from "../lib/network";
import { useRouter } from "vue-router";

type DialogState =
  | { kind: "remove"; task: DownloadTask }
  | { kind: "clear"; tab: DownloadTab }
  | { kind: "offline"; work: OfflineWork }
  | null;

const tab = ref<DownloadTab>("active");
const router = useRouter();
const lists = ref<Record<DownloadTab, DownloadTask[]>>({ active: [], completed: [], failed: [] });
const offline = ref<OfflineWork[]>([]);
const loading = ref(true);
const errorText = ref("");
const busy = ref<Record<number, boolean>>({});
const speeds = ref<Record<number, number>>({});
const dialog = ref<DialogState>(null);
const dialogBusy = ref(false);

const tabs = [
  { key: "active", label: "进行中", icon: Download },
  { key: "completed", label: "已完成", icon: CheckCircle2 },
  { key: "failed", label: "失败", icon: AlertTriangle },
] as const;

const counts = computed(() => ({
  active: lists.value.active.length,
  completed: lists.value.completed.length,
  failed: lists.value.failed.length,
}));

const current = computed(() => lists.value[tab.value]);

const emptyText: Record<DownloadTab, { title: string; description: string }> = {
  active: {
    title: "没有进行中的下载",
    description: "在作品详情页点击「下载」会在这里显示进度，可随时暂停或取消。",
  },
  completed: {
    title: "还没有已完成的下载",
    description: "已完成的任务会显示作品、音轨、文件大小与保存位置。",
  },
  failed: {
    title: "没有失败的任务",
    description: "下载失败时会保留任务记录与原因，可在此重试。",
  },
};

const samples: Record<number, { bytes: number; at: number }> = {};

function sampleSpeed(task: DownloadTask) {
  const now = performance.now();
  const prev = samples[task.id];
  samples[task.id] = { bytes: task.downloadedBytes, at: now };
  if (!prev) return;
  const dt = (now - prev.at) / 1000;
  if (dt < 0.2) return;
  const delta = task.downloadedBytes - prev.bytes;
  if (delta < 0) {
    speeds.value[task.id] = 0;
    return;
  }
  const instant = delta / dt;
  const old = speeds.value[task.id] ?? 0;
  speeds.value[task.id] = old > 0 ? old * 0.6 + instant * 0.4 : instant;
}

async function load() {
  loading.value = true;
  errorText.value = "";
  try {
    const [active, completed, failed] = await Promise.all([
      downloads.list("active"),
      downloads.list("completed"),
      downloads.list("failed"),
    ]);
    lists.value = { active, completed, failed };
    for (const task of active) sampleSpeed(task);
    offline.value = await downloads.localLibrary();
  } catch (err) {
    errorText.value = userMessage(err);
  } finally {
    loading.value = false;
  }
}

function upsert(task: DownloadTask) {
  const buckets: DownloadTab[] = ["active", "completed", "failed"];
  for (const key of buckets) {
    lists.value[key] = lists.value[key].filter((item) => item.id !== task.id);
  }
  if (task.status === "pending" || task.status === "running" || task.status === "paused") {
    lists.value.active = [task, ...lists.value.active];
    sampleSpeed(task);
    return;
  }
  if (task.status === "completed") {
    lists.value.completed = [task, ...lists.value.completed];
    void downloads.localLibrary().then((items) => (offline.value = items)).catch(() => {});
    return;
  }
  if (task.status === "failed" || task.status === "canceled") {
    lists.value.failed = [task, ...lists.value.failed];
  }
}

async function run(id: number, action: () => Promise<void>) {
  if (busy.value[id]) return;
  busy.value = { ...busy.value, [id]: true };
  try {
    await action();
    await load();
  } catch (err) {
    errorText.value = userMessage(err);
  } finally {
    busy.value = { ...busy.value, [id]: false };
  }
}

function pause(task: DownloadTask) {
  void run(task.id, () => downloads.pause(task.id));
}

function resume(task: DownloadTask) {
  void run(task.id, () => downloads.resume(task.id));
}

function retry(task: DownloadTask) {
  void run(task.id, () => downloads.retry(task.id));
}

function cancel(task: DownloadTask) {
  void run(task.id, () => downloads.cancel(task.id));
}

function openDir(task: DownloadTask) {
  void run(task.id, () => downloads.openFileDir(task.id));
}

async function confirmDialog(deleteFiles: boolean) {
  const state = dialog.value;
  if (!state || dialogBusy.value) return;
  dialogBusy.value = true;
  try {
    if (state.kind === "remove") {
      await downloads.removeTask(state.task.id, deleteFiles);
    } else if (state.kind === "clear") {
      await downloads.clearTasks(state.tab, deleteFiles);
    } else if (state.kind === "offline") {
      await downloads.removeOfflineWork(state.work.workId, deleteFiles);
    }
    dialog.value = null;
    await load();
  } catch (err) {
    errorText.value = userMessage(err);
  } finally {
    dialogBusy.value = false;
  }
}

function progressText(task: DownloadTask): string {
  if (task.totalBytes > 0) {
    return `${formatBytes(task.downloadedBytes)} / ${formatBytes(task.totalBytes)}`;
  }
  return formatBytes(task.downloadedBytes);
}

function percent(task: DownloadTask): number {
  if (task.totalBytes <= 0) return 0;
  return Math.min(100, Math.max(0, task.progress));
}

function statusLabel(task: DownloadTask): string {
  switch (task.status) {
    case "pending":
      return "等待中";
    case "running":
      return "下载中";
    case "paused":
      return "已暂停";
    case "completed":
      return "已完成";
    case "failed":
      return "失败";
    case "canceled":
      return "已取消";
    default:
      return task.status;
  }
}

function canOpenDir(task: DownloadTask): boolean {
  return task.status === "completed" && task.exists;
}

function dialogTitle(): string {
  const state = dialog.value;
  if (!state) return "";
  if (state.kind === "clear") return "清空当前分类的任务？";
  if (state.kind === "offline") return "删除这部作品的本地文件？";
  return "删除这条下载任务？";
}

function dialogDescription(): string {
  const state = dialog.value;
  if (!state) return "";
  if (state.kind === "clear") {
    return "「清除任务记录」只删除任务列表；「同时删除本地文件」还会移除已下载到本机的音频文件。";
  }
  if (state.kind === "offline") {
    return "删除记录后本地库中将不再显示这部作品；删除文件会同时移除磁盘上的音频文件，无法恢复。";
  }
  if (state.task.exists) {
    return "该任务的文件仍在磁盘上。「仅删除记录」保留文件；「删除记录并删除文件」会移除本地音频，无法恢复。";
  }
  return "该任务没有可删除的本地文件，仅移除任务记录。";
}

function canDeleteFiles(): boolean {
  const state = dialog.value;
  if (!state) return false;
  if (state.kind === "offline") return true;
  if (state.kind === "clear") return state.tab === "completed";
  return state.task.exists;
}

let unsubscribe: (() => void) | null = null;

onMounted(() => {
  void load();
  unsubscribe = Events.On("download:progress", (ev) => {
    const task = ev?.data as unknown as DownloadTask | undefined;
    if (task?.id) upsert(task);
  });
});

onBeforeUnmount(() => {
  unsubscribe?.();
});
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <div class="flex items-start justify-between gap-3">
      <div class="min-w-0">
        <h1 class="flex items-center gap-2 text-[24px] font-semibold" style="color: var(--text-1)">
          <HardDriveDownload :size="19" style="color: var(--text-2)" /> 下载
        </h1>
        <p class="mt-1 text-[12.5px]" style="color: var(--text-3)">
          仅保存来源明确提供下载地址的作品音频，下载记录与文件都只留在本机。
        </p>
      </div>
      <div class="flex shrink-0 items-center gap-2">
        <button
          type="button"
          class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[12.5px]"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
          @click="downloads.revealDownloadDir().catch(() => {})"
        >
          <FolderDown :size="13" /> 打开下载目录
        </button>
        <button
          v-if="current.length"
          type="button"
          class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[12.5px]"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
          @click="dialog = { kind: 'clear', tab }"
        >
          <Trash2 :size="13" /> 清空当前分类
        </button>
      </div>
    </div>

    <div class="mt-4 flex items-center gap-1.5">
      <button
        v-for="item in tabs"
        :key="item.key"
        type="button"
        class="flex items-center gap-1.5 rounded-full px-3.5 py-1.5 text-[13px] transition-colors"
        :style="
          tab === item.key
            ? 'background: rgba(146,119,232,0.14); border: 1px solid rgba(146,119,232,0.45); color: var(--theme-1)'
            : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
        "
        @click="tab = item.key"
      >
        <component :is="item.icon" :size="13" /> {{ item.label }}
        <span
          v-if="counts[item.key]"
          class="rounded-full px-1.5 text-[11px]"
          style="background: var(--bg-elev-2); color: var(--text-3)"
        >
          {{ counts[item.key] }}
        </span>
      </button>
    </div>

    <ErrorState
      v-if="errorText && !loading"
      class="mt-4"
      :message="errorText"
      :action-label="errorAction(errorText)?.label ?? ''"
      @retry="load"
      @action="navigateErrorTarget(router, errorText)"
    />

    <div v-if="loading" class="mt-6 flex flex-col gap-2">
      <div
        v-for="i in 3"
        :key="i"
        class="h-[72px] animate-pulse rounded-[10px]"
        style="background: var(--bg-elev-1)"
      />
    </div>

    <template v-else>
      <EmptyState
        v-if="!current.length"
        class="mt-6"
        :title="isOffline && !offline.length ? offlineEmpty.title : emptyText[tab].title"
        :description="isOffline && !offline.length ? offlineEmpty.description : emptyText[tab].description"
        :action-label="isOffline && !offline.length ? '重新加载' : '去发现作品'"
        @action="isOffline && !offline.length ? load() : router.push('/discover')"
      />

      <div v-else class="mt-4 flex flex-col gap-2">
        <div
          v-for="task in current"
          :key="task.id"
          class="rounded-[10px] px-4 py-3"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
        >
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <p class="truncate text-[13.5px]" style="color: var(--text-1)">
                {{ task.workTitle || task.workId }}
              </p>
              <p class="mt-0.5 truncate text-[12px]" style="color: var(--text-3)">
                {{ task.trackTitle || task.fileName }}
              </p>
              <p class="mt-1 truncate text-[11.5px]" style="color: var(--text-3)">
                {{ task.fileName }}
                <span v-if="task.numericId"> · RJ{{ String(task.numericId).padStart(8, "0") }}</span>
              </p>
            </div>

            <div class="flex shrink-0 items-center gap-1.5">
              <template v-if="task.status === 'running'">
                <button
                  type="button"
                  class="rounded-full px-2.5 py-1 text-[12px]"
                  style="background: var(--bg-elev-2); color: var(--text-2)"
                  :disabled="busy[task.id]"
                  @click="pause(task)"
                >
                  <Pause :size="12" class="inline align-middle" /> 暂停
                </button>
                <button
                  type="button"
                  class="rounded-full px-2.5 py-1 text-[12px]"
                  style="background: var(--bg-elev-2); color: var(--text-2)"
                  :disabled="busy[task.id]"
                  @click="cancel(task)"
                >
                  <X :size="12" class="inline align-middle" /> 取消
                </button>
              </template>

              <template v-else-if="task.status === 'paused' || task.status === 'pending'">
                <button
                  type="button"
                  class="rounded-full px-2.5 py-1 text-[12px]"
                  style="background: var(--bg-elev-2); color: var(--text-2)"
                  :disabled="busy[task.id]"
                  @click="resume(task)"
                >
                  <Play :size="12" class="inline align-middle" /> 继续
                </button>
                <button
                  type="button"
                  class="rounded-full px-2.5 py-1 text-[12px]"
                  style="background: var(--bg-elev-2); color: var(--text-2)"
                  :disabled="busy[task.id]"
                  @click="cancel(task)"
                >
                  <X :size="12" class="inline align-middle" /> 取消
                </button>
              </template>

              <template v-else-if="task.status === 'failed' || task.status === 'canceled'">
                <button
                  type="button"
                  class="rounded-full px-2.5 py-1 text-[12px]"
                  style="background: var(--bg-elev-2); color: var(--text-2)"
                  :disabled="busy[task.id]"
                  @click="retry(task)"
                >
                  <RotateCcw :size="12" class="inline align-middle" /> 重试
                </button>
              </template>

              <template v-else>
                <button
                  v-if="canOpenDir(task)"
                  type="button"
                  class="rounded-full px-2.5 py-1 text-[12px]"
                  style="background: var(--bg-elev-2); color: var(--text-2)"
                  :disabled="busy[task.id]"
                  @click="openDir(task)"
                >
                  <FolderOpen :size="12" class="inline align-middle" /> 所在目录
                </button>
              </template>

              <button
                type="button"
                class="flex h-[24px] w-[24px] items-center justify-center rounded-full"
                style="background: var(--bg-elev-2); color: var(--text-3)"
                aria-label="删除任务"
                @click="dialog = { kind: 'remove', task }"
              >
                <Trash2 :size="12" />
              </button>
            </div>
          </div>

          <div class="mt-2.5">
            <div class="flex items-center justify-between text-[11.5px]" style="color: var(--text-3)">
              <span>{{ progressText(task) }}</span>
              <span class="flex items-center gap-2">
                <span v-if="task.status === 'running' && speeds[task.id]">
                  {{ formatBytes(speeds[task.id]) }}/s
                </span>
                <span v-if="task.totalBytes > 0">{{ percent(task).toFixed(1) }}%</span>
                <span v-else-if="task.status === 'running'" class="flex items-center gap-1">
                  <Clock3 :size="11" /> 总大小未知
                </span>
                <span>{{ statusLabel(task) }}</span>
              </span>
            </div>
            <div class="mt-1 h-[3px] w-full overflow-hidden rounded-full" style="background: var(--bg-elev-2)">
              <div
                v-if="task.totalBytes > 0"
                class="h-full rounded-full transition-[width] duration-300"
                :style="`width: ${percent(task)}%; background: var(--theme-1)`"
              />
              <div
                v-else
                class="h-full w-1/3 rounded-full"
                :style="
                  task.status === 'running'
                    ? 'background: var(--theme-1); animation: dl-indeterminate 1.4s ease-in-out infinite'
                    : 'width: 0'
                "
              />
            </div>
            <p v-if="task.error" class="mt-1.5 text-[11.5px]" style="color: var(--color-danger)">
              {{ task.error }}
            </p>
          </div>
        </div>
      </div>

      <div v-if="offline.length" class="mt-8">
        <h2 class="flex items-center gap-2 text-[16px] font-semibold" style="color: var(--text-1)">
          <FolderDown :size="15" style="color: var(--text-2)" /> 本地库
        </h2>
        <p class="mt-1 text-[12px]" style="color: var(--text-3)">
          已完整保存到本机的作品，删除前会先确认是否同时移除文件。
        </p>
        <div class="mt-3 flex flex-col gap-2">
          <div
            v-for="work in offline"
            :key="work.workId"
            class="flex items-center justify-between gap-3 rounded-[10px] px-4 py-3"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
          >
            <div class="min-w-0">
              <p class="truncate text-[13.5px]" style="color: var(--text-1)">{{ work.title || work.workId }}</p>
              <p class="mt-0.5 truncate text-[11.5px]" style="color: var(--text-3)">
                {{ work.trackCount }} 个音轨 · {{ formatBytes(work.bytes) }} · 保存于
                {{ formatRelativeTime(work.createdAt) }}
              </p>
              <p class="mt-0.5 truncate text-[11px]" style="color: var(--text-3)">{{ work.dirPath }}</p>
            </div>
            <button
              type="button"
              class="flex h-[24px] w-[24px] shrink-0 items-center justify-center rounded-full"
              style="background: var(--bg-elev-2); color: var(--text-3)"
              aria-label="删除本地作品"
              @click="dialog = { kind: 'offline', work }"
            >
              <Trash2 :size="12" />
            </button>
          </div>
        </div>
      </div>
    </template>

    <div
      v-if="dialog"
      class="fixed inset-0 z-50 flex items-center justify-center"
      style="background: rgba(0, 0, 0, 0.55)"
      @click.self="dialog = null"
    >
      <div
        class="w-[400px] rounded-[12px] p-5"
        style="background: var(--color-panel); border: 1px solid var(--stroke)"
        role="dialog"
        aria-modal="true"
      >
        <p class="text-[15px] font-semibold" style="color: var(--text-1)">{{ dialogTitle() }}</p>
        <p class="mt-2 text-[12.5px] leading-relaxed" style="color: var(--text-3)">
          {{ dialogDescription() }}
        </p>
        <div class="mt-4 flex flex-wrap justify-end gap-2">
          <button
            type="button"
            class="rounded-[8px] px-3.5 py-1.5 text-[12.5px]"
            style="background: var(--bg-elev-2); color: var(--text-2)"
            @click="dialog = null"
          >
            取消
          </button>
          <button
            type="button"
            class="rounded-[8px] px-3.5 py-1.5 text-[12.5px]"
            style="background: var(--bg-elev-2); color: var(--text-1)"
            :disabled="dialogBusy"
            @click="confirmDialog(false)"
          >
            仅删除记录
          </button>
          <button
            v-if="canDeleteFiles()"
            type="button"
            class="rounded-[8px] px-3.5 py-1.5 text-[12.5px]"
            style="background: var(--color-danger); color: #fff"
            :disabled="dialogBusy"
            @click="confirmDialog(true)"
          >
            同时删除本地文件
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
@keyframes dl-indeterminate {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(300%);
  }
}
</style>