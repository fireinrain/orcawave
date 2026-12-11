<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { Users, Mic2, Tags, Search as SearchIcon, RefreshCw, ArrowLeft } from "@lucide/vue";
import WorkGrid from "../components/ui/WorkGrid.vue";
import WorkList from "../components/ui/WorkList.vue";
import ViewToggle from "../components/ui/ViewToggle.vue";
import EmptyState from "../components/ui/EmptyState.vue";
import ErrorState from "../components/ui/ErrorState.vue";
import { library, player } from "../lib/api";
import { useSettingsStore } from "../stores/settings";
import { usePlayerStore } from "../stores/player";
import { setViewMode, viewMode } from "../lib/viewMode";
import type { TaxonomyItem, TaxonomyKind, Work } from "../lib/types";
import { userMessage, navigateErrorTarget, errorAction } from "../lib/errors";
import { offline, offlineEmpty } from "../lib/network";

const route = useRoute();
const router = useRouter();
const settingsStore = useSettingsStore();
const playerStore = usePlayerStore();

const kind = computed<TaxonomyKind>(() => {
  const raw = String(route.params.kind ?? "tag");
  return (["tag", "circle", "va"].includes(raw) ? raw : "tag") as TaxonomyKind;
});

const kindMeta = {
  tag: { label: "标签", icon: Tags },
  circle: { label: "社团", icon: Users },
  va: { label: "声优", icon: Mic2 },
};

const selectedId = computed(() => String(route.params.id ?? ""));

const items = ref<TaxonomyItem[]>([]);
const itemsLoading = ref(false);
const itemsError = ref("");
const itemsKind = ref<TaxonomyKind | "">("");
const filter = ref("");

const works = ref<Work[]>([]);
const worksLoading = ref(false);
const worksLoadingMore = ref(false);
const worksError = ref("");
const page = ref(1);
const hasMore = ref(false);
const total = ref(0);

const title = computed(() => {
  if (!selectedId.value) return kindMeta[kind.value].label;
  const name = route.query.name;
  if (typeof name === "string" && name) return name;
  const hit = items.value.find((i) => i.id === selectedId.value);
  return hit?.name || kindMeta[kind.value].label;
});

const filteredItems = computed(() => {
  const sorted = [...items.value].sort((a, b) => (b.count || 0) - (a.count || 0));
  const q = filter.value.trim().toLowerCase();
  if (!q) return sorted;
  return sorted.filter((i) => i.name.toLowerCase().includes(q));
});

const currentId = computed(() => playerStore.state.WorkID);
const currentProgress = computed(() => {
  const dur = playerStore.state.Duration;
  if (!dur || dur <= 0) return 0;
  return (playerStore.state.Position / dur) * 100;
});

async function loadItems() {
  itemsLoading.value = true;
  itemsError.value = "";
  const requestKind = kind.value;
  try {
    const [tags, circles, vas] = await library.taxonomies(settingsStore.value.baseUrl);
    items.value = { tag: tags, circle: circles, va: vas }[requestKind] ?? [];
    itemsKind.value = requestKind;
  } catch (err) {
    itemsError.value = userMessage(err);
    items.value = [];
  } finally {
    itemsLoading.value = false;
  }
}

async function loadWorks(reset = true) {
  if (reset) {
    page.value = 1;
    worksLoading.value = true;
  } else {
    worksLoadingMore.value = true;
  }
  worksError.value = "";
  try {
    const result = await library.categoryWorks(
      settingsStore.value.baseUrl,
      kind.value,
      selectedId.value,
      page.value,
      24,
    );
    works.value = reset ? result.works : [...works.value, ...result.works];
    hasMore.value = result.hasMore;
    total.value = result.totalCount;
  } catch (err) {
    worksError.value = userMessage(err);
    if (reset) works.value = [];
  } finally {
    worksLoading.value = false;
    worksLoadingMore.value = false;
  }
}

async function loadMore() {
  if (!hasMore.value || worksLoadingMore.value) return;
  page.value += 1;
  await loadWorks(false);
}

function openItem(item: TaxonomyItem) {
  router.push({ path: `/category/${kind.value}/${item.id}`, query: { name: item.name } });
}

async function playWork(work: Work) {
  await player.playWork(settingsStore.value.baseUrl, work.numericId);
}

function openWork(work: Work) {
  router.push({ path: `/work/${work.workNo}` });
}

watch(
  () => [route.params.kind, route.params.id],
  ([nextKind]) => {
    if (itemsKind.value && itemsKind.value !== nextKind) {
      items.value = [];
      itemsKind.value = "";
    }
    works.value = [];
    filter.value = "";
    page.value = 1;
    hasMore.value = false;
    total.value = 0;
    worksError.value = "";
    if (selectedId.value) {
      void loadWorks();
      if (!items.value.length) void loadItems();
    } else {
      void loadItems();
    }
  },
  { immediate: true },
);
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <div class="flex items-center gap-2">
      <button
        v-if="selectedId"
        type="button"
        class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[12px]"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
        @click="router.push(`/category/${kind}`)"
      >
        <ArrowLeft :size="13" /> 返回
      </button>
      <component :is="kindMeta[kind].icon" :size="18" style="color: var(--text-2)" />
      <h1 class="min-w-0 truncate text-[21px] font-semibold" style="color: var(--text-1)">{{ title }}</h1>
      <span v-if="selectedId && total" class="text-[12px]" style="color: var(--text-3)">
        共 {{ total }} 部
      </span>
      <div v-if="selectedId" class="ml-auto">
        <ViewToggle :mode="viewMode" @change="setViewMode" />
      </div>
    </div>

    <template v-if="!selectedId">
      <p class="mt-0.5 text-[12.5px]" style="color: var(--text-3)">
        按作品数量排序，点选任意一项查看其作品列表。
      </p>

      <div
        class="mt-4 flex max-w-[420px] items-center gap-2 rounded-full px-4 py-2"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
      >
        <SearchIcon :size="15" style="color: var(--text-3)" />
        <input
          v-model="filter"
          type="search"
          :placeholder="`筛选${kindMeta[kind].label}名称`"
          class="w-full bg-transparent text-[13px] outline-none"
          style="color: var(--text-1); border: none"
        />
      </div>

      <ErrorState
        v-if="itemsError && !offline"
        class="mt-6"
        :message="itemsError"
        :action-label="errorAction(itemsError)?.label ?? ''"
        @retry="loadItems()"
        @action="navigateErrorTarget(router, itemsError)"
      />

      <div v-else-if="itemsLoading" class="mt-5 grid gap-2" style="grid-template-columns: repeat(auto-fill, minmax(180px, 1fr))">
        <div
          v-for="n in 18"
          :key="n"
          class="h-9 animate-pulse rounded-lg"
          style="background: var(--bg-elev-1)"
        />
      </div>

      <EmptyState
        v-else-if="offline && !filteredItems.length"
        class="mt-4"
        :title="offlineEmpty.title"
        :description="offlineEmpty.description"
        :action-label="offlineEmpty.actionLabel"
        @action="router.push('/downloads')"
      />

      <EmptyState
        v-else-if="!filteredItems.length"
        class="mt-4"
        title="没有匹配的条目"
        description="换个关键词试试，或稍后重试。"
        :action-label="filter.trim() ? '清除筛选' : '重新加载'"
        @action="filter.trim() ? (filter = '') : loadItems()"
      />

      <div
        v-else
        class="mt-4 grid gap-2"
        style="grid-template-columns: repeat(auto-fill, minmax(180px, 1fr))"
      >
        <button
          v-for="item in filteredItems"
          :key="item.id"
          type="button"
          class="flex items-center justify-between gap-2 rounded-lg px-3 py-2 text-left transition-colors"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
          @click="openItem(item)"
        >
          <span class="min-w-0 flex-1 truncate text-[12.5px]" style="color: var(--text-2)">
            {{ item.name }}
          </span>
          <span class="shrink-0 text-[11px] tabular-nums" style="color: var(--text-3)">
            {{ item.count }}
          </span>
        </button>
      </div>
    </template>

    <template v-else>
      <p class="mt-0.5 text-[12.5px]" style="color: var(--text-3)">
        {{ kindMeta[kind].label }}「{{ title }}」下的全部作品。
      </p>

      <ErrorState
        v-if="worksError && !offline"
        class="mt-6"
        :message="worksError"
        :action-label="errorAction(worksError)?.label ?? ''"
        @retry="loadWorks()"
        @action="navigateErrorTarget(router, worksError)"
      />

      <template v-else>
        <WorkGrid v-if="worksLoading" class="mt-5"
        :mode="viewMode" :works="[]" loading :skeleton-count="8" />

        <EmptyState
          v-else-if="!works.length"
          class="mt-4"
          :title="offline ? offlineEmpty.title : '暂无作品'"
          :description="offline ? offlineEmpty.description : '该条目下还没有收录作品。'"
          :action-label="offline ? offlineEmpty.actionLabel : '重新加载'"
          @action="offline ? router.push('/downloads') : loadWorks()"
        />

        <template v-else>
          <WorkList
            v-if="viewMode === 'list'"
            class="mt-5"
            :works="works"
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
            :works="works"
            :current-id="currentId"
            :progress="currentProgress"
            @play="playWork"
            @open="openWork"
          />
          <div v-if="hasMore" class="mt-6 flex justify-center">
            <button
              type="button"
              class="flex items-center gap-1.5 rounded-full px-4 py-1.5 text-[12.5px] disabled:opacity-60"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
              :disabled="worksLoadingMore"
              @click="loadMore"
            >
              <RefreshCw :size="13" /> {{ worksLoadingMore ? "加载中…" : "加载更多" }}
            </button>
          </div>
        </template>
      </template>
    </template>
  </div>
</template>