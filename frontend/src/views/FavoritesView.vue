<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { Heart, Search, X } from "@lucide/vue";
import WorkGrid from "../components/ui/WorkGrid.vue";
import WorkList from "../components/ui/WorkList.vue";
import ViewToggle from "../components/ui/ViewToggle.vue";
import EmptyState from "../components/ui/EmptyState.vue";
import ErrorState from "../components/ui/ErrorState.vue";
import { library, player } from "../lib/api";
import { useSettingsStore } from "../stores/settings";
import { usePlayerStore } from "../stores/player";
import { setViewMode, viewMode } from "../lib/viewMode";
import type { Work } from "../lib/types";
import { userMessage, navigateErrorTarget, errorAction } from "../lib/errors";
import { offline, offlineEmpty } from "../lib/network";

type SortKey = "favorited" | "title" | "recent";

const router = useRouter();
const settingsStore = useSettingsStore();
const playerStore = usePlayerStore();

const works = ref<Work[]>([]);
const loading = ref(true);
const loadingMore = ref(false);
const error = ref("");
const page = ref(1);
const hasMore = ref(false);
const total = ref(0);
const query = ref("");
const sort = ref<SortKey>("favorited");
const favoriteTimes = ref<Record<string, string>>({});
const lastPlayed = ref<Record<string, string>>({});
const removing = ref<string[]>([]);

const currentId = computed(() => playerStore.state.WorkID);
const currentProgress = computed(() => {
  const dur = playerStore.state.Duration;
  if (!dur || dur <= 0) return 0;
  return (playerStore.state.Position / dur) * 100;
});

const sortTabs = [
  { key: "favorited", label: "收藏时间" },
  { key: "title", label: "作品名" },
  { key: "recent", label: "最近播放" },
] as const;

function timeOf(map: Record<string, string>, work: Work): number {
  const raw = map[work.id] ?? map[work.workNo] ?? "";
  const ts = raw ? new Date(raw).getTime() : 0;
  return Number.isFinite(ts) ? ts : 0;
}

const filteredWorks = computed(() => {
  const keyword = query.value.trim().toLowerCase();
  const list = keyword
    ? works.value.filter((work) =>
        [work.title, work.circle, work.workNo, ...(work.tags ?? [])]
          .join(" ")
          .toLowerCase()
          .includes(keyword),
      )
    : works.value.slice();

  list.sort((a, b) => {
    if (sort.value === "title") return a.title.localeCompare(b.title, "zh-Hans-CN");
    if (sort.value === "recent") return timeOf(lastPlayed.value, b) - timeOf(lastPlayed.value, a);
    return timeOf(favoriteTimes.value, b) - timeOf(favoriteTimes.value, a);
  });
  return list;
});

const countLabel = computed(() => (total.value ? `共 ${total.value} 部收藏` : ""));

async function load(reset = true) {
  if (reset) {
    page.value = 1;
    loading.value = true;
    error.value = "";
  }
  try {
    const result = await library.favorites(settingsStore.value.baseUrl, page.value, 30);
    works.value = reset ? result.works : [...works.value, ...result.works];
    hasMore.value = result.hasMore;
    total.value = result.totalCount;
    if (reset) await loadLocalMaps();
  } catch (err) {
    error.value = userMessage(err);
  } finally {
    loading.value = false;
    loadingMore.value = false;
  }
}

async function loadLocalMaps() {
  const [times, history] = await Promise.all([
    library.favoriteTimes().catch(() => ({}) as Record<string, string>),
    player.listHistory(200).catch(() => []),
  ]);
  favoriteTimes.value = times;
  const map: Record<string, string> = {};
  for (const entry of history) {
    const prev = map[entry.WorkID] ?? "";
    if (!prev || new Date(entry.PlayedAt).getTime() > new Date(prev).getTime()) {
      map[entry.WorkID] = entry.PlayedAt;
    }
  }
  lastPlayed.value = map;
}

async function loadMore() {
  if (!hasMore.value || loadingMore.value) return;
  loadingMore.value = true;
  page.value += 1;
  await load(false);
}

async function playWork(work: Work) {
  await player.playWork(settingsStore.value.baseUrl, work.numericId);
}

function openWork(work: Work) {
  router.push({ path: `/work/${work.workNo}` });
}

async function unfavorite(work: Work) {
  if (removing.value.includes(work.id)) return;
  removing.value = [...removing.value, work.id];
  try {
    await library.setFavorite(settingsStore.value.baseUrl, work.numericId, false);
    works.value = works.value.filter((item) => item.id !== work.id);
    total.value = Math.max(0, total.value - 1);
  } catch (err) {
    error.value = userMessage(err);
  } finally {
    removing.value = removing.value.filter((id) => id !== work.id);
  }
}

onMounted(() => load());
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0">
        <h1 class="flex items-center gap-2 text-[24px] font-semibold" style="color: var(--text-1)">
          <Heart :size="19" style="color: var(--theme-1)" /> 收藏
        </h1>
        <p class="mt-1 text-[12.5px]" style="color: var(--text-3)">
          与站点「收藏」同步<span v-if="countLabel"> · {{ countLabel }}</span>
        </p>
      </div>

      <div class="flex shrink-0 items-center gap-2">
        <div
          class="flex items-center gap-1.5 rounded-full px-3 py-1.5"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
        >
          <Search :size="13" style="color: var(--text-3)" />
          <input
            v-model="query"
            type="search"
            placeholder="搜索收藏"
            class="w-[140px] bg-transparent text-[12.5px] outline-none"
            style="color: var(--text-1)"
          />
          <button
            v-if="query"
            type="button"
            class="flex items-center"
            aria-label="清空搜索"
            @click="query = ''"
          >
            <X :size="12" style="color: var(--text-3)" />
          </button>
        </div>
        <ViewToggle :mode="viewMode" @change="setViewMode" />
      </div>
    </div>

    <div class="mt-4 flex items-center gap-1.5">
      <button
        v-for="item in sortTabs"
        :key="item.key"
        type="button"
        class="rounded-full px-3.5 py-1.5 text-[13px] transition-colors"
        :style="
          sort === item.key
            ? 'background: rgba(146,119,232,0.14); border: 1px solid rgba(146,119,232,0.45); color: var(--theme-1)'
            : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
        "
        @click="sort = item.key as SortKey"
      >
        {{ item.label }}
      </button>
    </div>

    <ErrorState
      v-if="error && !offline"
      class="mt-6"
      :message="error"
      :action-label="errorAction(error)?.label ?? ''"
      @retry="load()"
      @action="navigateErrorTarget(router, error)"
    />

    <template v-else>
      <WorkGrid v-if="loading" class="mt-5" :mode="viewMode" :works="[]" loading :skeleton-count="10" />

      <EmptyState
        v-else-if="!filteredWorks.length"
        class="mt-6"
        :title="query ? '没有匹配的收藏' : offline ? offlineEmpty.title : '还没有收藏作品'"
        :description="
          query
            ? '换个关键词试试，或清空搜索查看全部收藏。'
            : offline
              ? offlineEmpty.description
              : '在作品详情页点按收藏后，作品会出现在这里，并写入本地数据库。'
        "
        :action-label="query ? '清空搜索' : offline ? offlineEmpty.actionLabel : '去发现作品'"
        @action="query ? (query = '') : router.push(offline ? '/downloads' : '/discover')"
      />

      <template v-else>
        <WorkList
          v-if="viewMode === 'list'"
          class="mt-5"
          :works="filteredWorks"
          :current-id="currentId"
          :playing="playerStore.playing"
          :progress="currentProgress"
          @play="playWork"
          @open="openWork"
        />
        <WorkGrid
          v-else
          class="mt-5"
          :mode="viewMode"
          :works="filteredWorks"
          :current-id="currentId"
          :progress="currentProgress"
          removable
          remove-label="取消收藏"
          @play="playWork"
          @open="openWork"
          @remove="unfavorite"
        />

        <div v-if="hasMore && !query" class="mt-6 flex justify-center">
          <button
            type="button"
            class="rounded-full px-5 py-2 text-[13px] disabled:opacity-60"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
            :disabled="loadingMore"
            @click="loadMore"
          >
            {{ loadingMore ? "加载中…" : "加载更多" }}
          </button>
        </div>
      </template>
    </template>
  </div>
</template>