<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { Trash2, Play, History, RotateCcw, X } from "@lucide/vue";
import EmptyState from "../components/ui/EmptyState.vue";
import ErrorState from "../components/ui/ErrorState.vue";
import { player } from "../lib/api";
import { useSettingsStore } from "../stores/settings";
import { formatDuration, formatRelativeTime } from "../lib/format";
import type { HistoryEntry, ResumeEntry } from "../lib/types";
import { userMessage, navigateErrorTarget, errorAction } from "../lib/errors";

type Tab = "resume" | "recent";

const route = useRoute();
const router = useRouter();
const settingsStore = useSettingsStore();

const tab = ref<Tab>("resume");
const resumeItems = ref<ResumeEntry[]>([]);
const historyItems = ref<HistoryEntry[]>([]);
const loading = ref(true);
const error = ref("");
const confirmClear = ref(false);
const historyEnabled = computed(() => settingsStore.value.historyEnabled !== false);

function normalizeTab(value: unknown): Tab {
  return value === "recent" ? "recent" : "resume";
}

async function load() {
  loading.value = true;
  error.value = "";
  await settingsStore.load();
  if (!historyEnabled.value) {
    resumeItems.value = [];
    historyItems.value = [];
    loading.value = false;
    return;
  }
  try {
    const [resume, recent] = await Promise.all([player.listResume(60), player.listHistory(80)]);
    resumeItems.value = resume;
    historyItems.value = recent;
  } catch (err) {
    // 规格书 §17.2：本地数据读取失败要给出可重试提示，而不是留空列表。
    error.value = userMessage(err);
  } finally {
    loading.value = false;
  }
}

async function toggleHistory() {
  await settingsStore.update({ historyEnabled: !historyEnabled.value });
  await load();
}

async function resume(entry: ResumeEntry) {
  await player.playWork(settingsStore.value.baseUrl, entry.NumericID);
}

function openWork(entry: { WorkID: string }) {
  router.push(`/work/${entry.WorkID}`);
}

async function removeOne(entry: HistoryEntry) {
  await player.deleteHistoryItem(entry.ID);
  historyItems.value = historyItems.value.filter((item) => item.ID !== entry.ID);
}

async function doClear() {
  await player.clearHistory();
  historyItems.value = [];
  confirmClear.value = false;
}

function progressPercent(entry: ResumeEntry): number {
  if (!entry.DurationMS || entry.DurationMS <= 0) return 0;
  return Math.min(100, Math.max(0, (entry.PositionMS / entry.DurationMS) * 100));
}

function switchTab(next: Tab) {
  if (tab.value === next) return;
  tab.value = next;
  router.replace({ query: { ...route.query, tab: next } });
}

watch(
  () => route.query.tab,
  (value) => {
    const next = normalizeTab(value);
    if (next !== tab.value) tab.value = next;
  },
  { immediate: true },
);

onMounted(load);
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <div class="flex items-start justify-between gap-3">
      <div class="min-w-0">
        <h1 class="flex items-center gap-2 text-[24px] font-semibold" style="color: var(--text-1)">
          <History :size="19" style="color: var(--text-2)" /> 历史
        </h1>
        <p class="mt-1 text-[12.5px]" style="color: var(--text-3)">
          仅记录在本机，用于继续收听最近听过的曲目。
        </p>
      </div>
      <div class="flex shrink-0 items-center gap-3">
        <button
          type="button"
          class="text-[11.5px] underline-offset-2 hover:underline"
          style="color: var(--text-3)"
          @click="toggleHistory"
        >
          {{ historyEnabled ? "关闭历史记录" : "开启历史记录" }}
        </button>
        <button
          v-if="tab === 'recent' && historyItems.length"
          type="button"
          class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[12.5px]"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
          @click="confirmClear = true"
        >
          <Trash2 :size="13" /> 清空历史
        </button>
      </div>
    </div>

    <div class="mt-4 flex items-center gap-1.5">
      <button
        v-for="item in [
          { key: 'resume', label: '继续收听', icon: RotateCcw },
          { key: 'recent', label: '最近播放', icon: History },
        ]"
        :key="item.key"
        type="button"
        class="flex items-center gap-1.5 rounded-full px-3.5 py-1.5 text-[13px] transition-colors"
        :style="
          tab === item.key
            ? 'background: rgba(146,119,232,0.14); border: 1px solid rgba(146,119,232,0.45); color: var(--theme-1)'
            : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
        "
        @click="switchTab(item.key as Tab)"
      >
        <component :is="item.icon" :size="13" /> {{ item.label }}
      </button>
    </div>

    <div
      v-if="!historyEnabled"
      class="mt-5 rounded-[10px] px-4 py-3 text-[12.5px]"
      style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-3)"
    >
      历史记录已关闭，播放不会写入记录。重新开启后会继续记录新的播放进度。
    </div>

    <template v-else>
      <div v-if="loading" class="mt-5 flex flex-col gap-2">
        <div v-for="n in 5" :key="n" class="h-14 animate-pulse rounded-lg" style="background: var(--bg-elev-1)"></div>
      </div>

      <ErrorState
        v-else-if="error"
        class="mt-6"
        :message="error"
        :action-label="errorAction(error)?.label ?? ''"
        @retry="load"
        @action="navigateErrorTarget(router, error)"
      />

      <template v-else-if="tab === 'resume'">
        <EmptyState
          v-if="!resumeItems.length"
          class="mt-6"
          title="还没有可继续收听的内容"
          description="播放任意音轨后，这里会记录断点，方便下次从上次位置接着听。"
          action-label="去发现作品"
          @action="router.push('/discover')"
        />
        <div v-else class="mt-4 flex flex-col gap-2">
          <article
            v-for="entry in resumeItems"
            :key="entry.WorkID"
            class="flex items-center gap-3 rounded-[10px] px-3 py-2.5"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
          >
            <button
              type="button"
              class="h-12 w-12 shrink-0 overflow-hidden rounded-[8px]"
              style="background: var(--bg-elev-2); border: 1px solid var(--stroke)"
              :aria-label="`查看 ${entry.Title || entry.WorkID}`"
              @click="openWork(entry)"
            >
              <img
                v-if="entry.CoverURL"
                :src="entry.CoverURL"
                :alt="entry.Title"
                loading="lazy"
                class="h-full w-full object-cover"
              />
            </button>

            <div class="min-w-0 flex-1">
              <button type="button" class="block w-full text-left" @click="openWork(entry)">
                <p class="truncate text-[13.5px]" style="color: var(--text-1)">
                  {{ entry.Title || entry.WorkID }}
                </p>
              </button>
              <p class="mt-0.5 flex items-center gap-2 text-[11.5px]" style="color: var(--text-3)">
                <span>第 {{ entry.TrackIndex + 1 }} 轨</span>
                <span>·</span>
                <span class="tabular-nums">
                  {{ formatDuration(entry.PositionMS / 1000) }} / {{ formatDuration(entry.DurationMS / 1000) }}
                </span>
                <span>·</span>
                <span>{{ formatRelativeTime(entry.UpdatedAt) }}</span>
              </p>
              <div class="mt-1.5 h-1 w-full overflow-hidden rounded-full" style="background: var(--bg-elev-2)">
                <div
                  class="h-full rounded-full"
                  :style="{ width: progressPercent(entry) + '%', background: 'var(--grad)' }"
                ></div>
              </div>
            </div>

            <button
              type="button"
              class="flex shrink-0 items-center gap-1.5 rounded-full px-3 py-1.5 text-[12px]"
              style="background: var(--bg-elev-2); color: var(--theme-1)"
              @click="resume(entry)"
            >
              <Play :size="12" fill="currentColor" /> 继续播放
            </button>
          </article>
        </div>
      </template>

      <template v-else>
        <EmptyState
          v-if="!historyItems.length"
          class="mt-6"
          title="还没有播放记录"
          description="播放任意作品后，这里会按最近播放时间倒序记录曲目。"
          action-label="去发现作品"
          @action="router.push('/discover')"
        />
        <div v-else class="mt-4 flex flex-col gap-1.5">
          <div
            v-for="entry in historyItems"
            :key="entry.ID"
            class="group flex items-center gap-3 rounded-[10px] px-3 py-2.5"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
          >
            <button
              type="button"
              class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full"
              style="background: var(--bg-elev-2); color: var(--text-2)"
              aria-label="播放"
              @click="player.playWork(settingsStore.value.baseUrl, entry.NumericID)"
            >
              <Play :size="13" fill="currentColor" />
            </button>

            <button type="button" class="min-w-0 flex-1 text-left" @click="openWork(entry)">
              <p class="truncate text-[13.5px]" style="color: var(--text-1)">{{ entry.Title || entry.WorkID }}</p>
              <p class="mt-0.5 flex items-center gap-2 text-[11.5px]" style="color: var(--text-3)">
                <span class="tabular-nums">{{ entry.WorkID }}</span>
                <span>·</span>
                <span>第 {{ entry.TrackIndex + 1 }} 轨</span>
                <span v-if="entry.PositionMS > 0">· {{ formatDuration(entry.PositionMS / 1000) }}</span>
              </p>
            </button>

            <span class="shrink-0 text-[11px]" style="color: var(--text-3)">
              {{ formatRelativeTime(entry.PlayedAt) }}
            </span>
            <button
              type="button"
              class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full opacity-0 transition-opacity group-hover:opacity-100"
              style="background: var(--bg-elev-2); color: var(--text-3)"
              aria-label="删除这条记录"
              @click="removeOne(entry)"
            >
              <X :size="12" />
            </button>
          </div>
        </div>
      </template>
    </template>

    <div
      v-if="confirmClear"
      class="fixed inset-0 z-50 flex items-center justify-center"
      style="background: rgba(0, 0, 0, 0.55)"
      @click.self="confirmClear = false"
    >
      <div
        class="w-[380px] rounded-[12px] p-5"
        style="background: var(--color-panel); border: 1px solid var(--stroke)"
        role="dialog"
        aria-modal="true"
        aria-labelledby="clear-history-title"
      >
        <p id="clear-history-title" class="text-[15px] font-semibold" style="color: var(--text-1)">清空播放历史？</p>
        <p class="mt-2 text-[12.5px]" style="color: var(--text-3)">
          只会删除本地播放记录，不会影响收藏、下载和缓存文件。此操作不可撤销。
        </p>
        <div class="mt-4 flex justify-end gap-2">
          <button
            type="button"
            class="rounded-[8px] px-3.5 py-1.5 text-[12.5px]"
            style="background: var(--bg-elev-2); color: var(--text-2)"
            @click="confirmClear = false"
          >
            取消
          </button>
          <button
            type="button"
            class="rounded-[8px] px-3.5 py-1.5 text-[12.5px]"
            style="background: var(--color-danger); color: #fff"
            @click="doClear"
          >
            确认清空
          </button>
        </div>
      </div>
    </div>
  </div>
</template>