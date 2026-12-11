<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { Search as SearchIcon, RefreshCw, X, SlidersHorizontal, Users, Mic2, Tags } from "@lucide/vue";
import WorkGrid from "../components/ui/WorkGrid.vue";
import WorkList from "../components/ui/WorkList.vue";
import ViewToggle from "../components/ui/ViewToggle.vue";
import EmptyState from "../components/ui/EmptyState.vue";
import ErrorState from "../components/ui/ErrorState.vue";
import { library, player } from "../lib/api";
import { useSettingsStore } from "../stores/settings";
import { usePlayerStore } from "../stores/player";
import { setViewMode, viewMode } from "../lib/viewMode";
import type { TaxonomyItem, Work } from "../lib/types";
import { userMessage, navigateErrorTarget, errorAction } from "../lib/errors";
import { offline, offlineEmpty } from "../lib/network";

type SearchTab = "all" | "work" | "va" | "circle" | "tag";

const route = useRoute();
const router = useRouter();
const settingsStore = useSettingsStore();
const playerStore = usePlayerStore();

const tabs = [
  { key: "all", label: "全部" },
  { key: "work", label: "作品" },
  { key: "va", label: "CV" },
  { key: "circle", label: "Circle" },
  { key: "tag", label: "Tag" },
] as const;

function normalizeTab(value: unknown): SearchTab {
  return (["all", "work", "va", "circle", "tag"] as const).includes(value as SearchTab)
    ? (value as SearchTab)
    : "all";
}

const tab = ref<SearchTab>(normalizeTab(route.query.type));
const keyword = ref(String(route.query.q ?? ""));
const works = ref<Work[]>([]);
const loading = ref(false);
const loadingMore = ref(false);
const error = ref("");
const searched = ref(false);
const page = ref(1);
const hasMore = ref(false);
const total = ref(0);
const filtersOpen = ref(false);

const sortOrder = ref<"release" | "rate_average_2dp" | "popular">("release");
const tagOptions = ref<TaxonomyItem[]>([]);
const circleOptions = ref<TaxonomyItem[]>([]);
const vaOptions = ref<TaxonomyItem[]>([]);
const selectedTags = ref<string[]>([]);
const tagMode = ref<"and" | "or">("and");
const selectedCircle = ref("");
const selectedVA = ref("");
const durationMin = ref(0);
const ratingMin = ref(0);
const subtitleOnly = ref(false);
const language = ref("");

const languageOptions = [
  { value: "", label: "语言不限" },
  { value: "CHI_HANS", label: "简中" },
  { value: "CHI_HANT", label: "繁中" },
  { value: "JPN", label: "日文" },
  { value: "ENG", label: "英文" },
];

const hasDslFilter = computed(
  () => Boolean(selectedTags.value.length || selectedCircle.value || selectedVA.value),
);

const filterDsl = computed(() => {
  const parts: string[] = [];
  if (selectedCircle.value) parts.push(`$circle:${selectedCircle.value}$`);
  if (selectedVA.value) parts.push(`$va:${selectedVA.value}$`);
  if (ratingMin.value > 0) parts.push(`$rate:${ratingMin.value}$`);
  if (durationMin.value > 0) parts.push(`$duration:${durationMin.value}$`);
  return parts;
});

const composedKeyword = computed(() => {
  const parts: string[] = [];
  const base = keyword.value.trim();
  if (base) parts.push(base);
  if (tagMode.value === "and") {
    for (const tag of selectedTags.value) parts.push(`$tag:${tag}$`);
  }
  parts.push(...filterDsl.value);
  return parts.join(" ").trim();
});

const rjPattern = computed(
  () => !hasDslFilter.value && /^(rj)?\d{6,}$/i.test(keyword.value.trim()),
);

const currentId = computed(() => playerStore.state.WorkID);
const currentProgress = computed(() => {
  const dur = playerStore.state.Duration;
  if (!dur || dur <= 0) return 0;
  return (playerStore.state.Position / dur) * 100;
});

const orSearching = computed(() => tagMode.value === "or" && selectedTags.value.length > 0);

const visibleWorks = computed(() => {
  if (!language.value) return works.value;
  return works.value.filter((work) =>
    (work.editions ?? []).some((edition) => edition.lang === language.value),
  );
});

const activeChips = computed(() => {
  const chips: { key: string; label: string; clear: () => void }[] = [];
  for (const tag of selectedTags.value) {
    chips.push({ key: `tag:${tag}`, label: `Tag · ${tag}`, clear: () => removeTag(tag) });
  }
  if (selectedCircle.value) {
    chips.push({ key: "circle", label: `Circle · ${selectedCircle.value}`, clear: () => (selectedCircle.value = "") });
  }
  if (selectedVA.value) {
    chips.push({ key: "va", label: `CV · ${selectedVA.value}`, clear: () => (selectedVA.value = "") });
  }
  if (durationMin.value) {
    chips.push({
      key: "duration",
      label: `时长 ≥ ${durationMin.value / 60} 分钟`,
      clear: () => (durationMin.value = 0),
    });
  }
  if (ratingMin.value) {
    chips.push({ key: "rating", label: `评分 ≥ ${ratingMin.value}`, clear: () => (ratingMin.value = 0) });
  }
  if (subtitleOnly.value) {
    chips.push({ key: "subtitle", label: "含字幕", clear: () => (subtitleOnly.value = false) });
  }
  if (language.value) {
    const label = languageOptions.find((item) => item.value === language.value)?.label ?? language.value;
    chips.push({ key: "language", label: `语言 · ${label}`, clear: () => (language.value = "") });
  }
  return chips;
});

const hasAnyFilter = computed(() => activeChips.value.length > 0);

async function loadTaxonomies() {
  try {
    const [tags, circles, vas] = await library.taxonomies(settingsStore.value.baseUrl);
    tagOptions.value = tags.slice(0, 200);
    circleOptions.value = circles.slice(0, 200);
    vaOptions.value = vas.slice(0, 200);
  } catch {
    tagOptions.value = [];
    circleOptions.value = [];
    vaOptions.value = [];
  }
}

function clearFilters() {
  selectedTags.value = [];
  tagMode.value = "and";
  selectedCircle.value = "";
  selectedVA.value = "";
  durationMin.value = 0;
  ratingMin.value = 0;
  subtitleOnly.value = false;
  language.value = "";
}

const RECENT_KEY = "orcawave.recentSearches";

function loadRecent(): string[] {
  try {
    const raw = localStorage.getItem(RECENT_KEY);
    const parsed = raw ? JSON.parse(raw) : [];
    return Array.isArray(parsed) ? parsed.filter((v): v is string => typeof v === "string").slice(0, 8) : [];
  } catch {
    return [];
  }
}

const recentSearches = ref<string[]>(loadRecent());

function pushRecent(q: string) {
  const list = [q, ...recentSearches.value.filter((v) => v !== q)].slice(0, 8);
  recentSearches.value = list;
  try {
    localStorage.setItem(RECENT_KEY, JSON.stringify(list));
  } catch {
    // 存储不可用时仅保留内存状态
  }
}

function clearRecent() {
  recentSearches.value = [];
  try {
    localStorage.removeItem(RECENT_KEY);
  } catch {
    // 忽略
  }
}

let timer: number | undefined;
let requestId = 0;

async function runOrSearch(reset: boolean, token: number) {
  const base = keyword.value.trim();
  const extras = filterDsl.value;
  const tags = selectedTags.value;
  const results = await Promise.all(
    tags.map((tag) => {
      const kw = [base, `$tag:${tag}$`, ...extras].filter(Boolean).join(" ");
      return library.search(settingsStore.value.baseUrl, kw, 1, 30, sortOrder.value, "desc", subtitleOnly.value);
    }),
  );
  if (token !== requestId) return;
  const merged: Work[] = [];
  const seen = new Set<string>();
  for (const result of results) {
    for (const work of result.works) {
      const key = work.id || work.workNo;
      if (seen.has(key)) continue;
      seen.add(key);
      merged.push(work);
    }
  }
  works.value = reset ? merged : [...works.value, ...merged.filter((w) => !works.value.some((x) => x.id === w.id))];
  hasMore.value = false;
  total.value = works.value.length;
}

async function runSearch(reset = true) {
  const q = composedKeyword.value;
  if (!q && !orSearching.value) {
    works.value = [];
    searched.value = false;
    hasMore.value = false;
    total.value = 0;
    return;
  }

  requestId += 1;
  const token = requestId;

  if (reset) {
    page.value = 1;
    loading.value = true;
  } else {
    loadingMore.value = true;
  }
  error.value = "";
  searched.value = true;
  if (reset) pushRecent(keyword.value.trim() || selectedTags.value.join(" / "));

  try {
    if (orSearching.value) {
      await runOrSearch(reset, token);
    } else if (rjPattern.value) {
      const numeric = Number(q.replace(/^rj/i, ""));
      const work = await library.getWork(settingsStore.value.baseUrl, numeric);
      if (token !== requestId) return;
      works.value = [work];
      hasMore.value = false;
      total.value = 1;
    } else {
      const result = await library.search(
        settingsStore.value.baseUrl,
        q,
        page.value,
        30,
        sortOrder.value,
        "desc",
        subtitleOnly.value,
      );
      if (token !== requestId) return;
      works.value = reset ? result.works : [...works.value, ...result.works];
      hasMore.value = result.hasMore;
      total.value = result.totalCount;
    }
  } catch (err) {
    if (token !== requestId) return;
    error.value = userMessage(err);
    if (reset) works.value = [];
  } finally {
    if (token === requestId) {
      loading.value = false;
      loadingMore.value = false;
    }
  }
}

async function loadMore() {
  if (!hasMore.value || loadingMore.value || rjPattern.value) return;
  page.value += 1;
  await runSearch(false);
}

function syncQuery() {
  const query: Record<string, string> = {};
  const q = keyword.value.trim();
  if (q) query.q = q;
  if (tab.value !== "all") query.type = tab.value;
  if (selectedCircle.value) query.circle = selectedCircle.value;
  if (selectedVA.value) query.va = selectedVA.value;
  if (selectedTags.value.length) query.tag = selectedTags.value.join(",");
  if (subtitleOnly.value) query.subtitle = "1";
  if (language.value) query.lang = language.value;
  router.replace({ path: "/search", query });
}

watch(keyword, () => {
  window.clearTimeout(timer);
  const delay = rjPattern.value ? 0 : 300;
  timer = window.setTimeout(() => {
    void runSearch();
    syncQuery();
  }, delay);
});

watch(
  [sortOrder, selectedTags, tagMode, selectedCircle, selectedVA, durationMin, ratingMin, subtitleOnly, language],
  () => {
    if (composedKeyword.value) void runSearch();
    syncQuery();
  },
);

watch(tab, () => {
  works.value = [];
  searched.value = false;
  total.value = 0;
  hasMore.value = false;
  if (keyword.value.trim() && tab.value === "all") void runSearch();
  syncQuery();
});

function useRecent(q: string) {
  keyword.value = q;
}

function onTagPick(name: string, event: Event) {
  const select = event.target as HTMLSelectElement;
  select.value = "";
  if (!name || selectedTags.value.includes(name)) return;
  selectedTags.value = [...selectedTags.value, name];
}

function removeTag(name: string) {
  selectedTags.value = selectedTags.value.filter((t) => t !== name);
}

function searchTag(name: string) {
  if (selectedTags.value.includes(name)) {
    void runSearch();
    return;
  }
  selectedTags.value = [...selectedTags.value, name];
}

const suggestedTags = computed(() => tagOptions.value.slice(0, 12));

const taxonomyTab = computed(() => {
  if (tab.value === "va") return { kind: "va" as const, label: "CV", icon: Mic2, items: vaOptions.value };
  if (tab.value === "circle") return { kind: "circle" as const, label: "Circle", icon: Users, items: circleOptions.value };
  if (tab.value === "tag") return { kind: "tag" as const, label: "Tag", icon: Tags, items: tagOptions.value };
  return null;
});

const taxonomyResults = computed(() => {
  const current = taxonomyTab.value;
  if (!current) return [];
  const q = keyword.value.trim().toLowerCase();
  const list = q ? current.items.filter((item) => item.name.toLowerCase().includes(q)) : current.items;
  return [...list].sort((a, b) => (b.count || 0) - (a.count || 0)).slice(0, 60);
});

function openTaxonomy(item: TaxonomyItem) {
  router.push({ path: `/category/${item.kind}/${item.id}`, query: { name: item.name } });
}

watch(
  () => route.query.q,
  (next) => {
    if (typeof next === "string" && next !== keyword.value) {
      keyword.value = next;
      void runSearch();
    }
  },
);

function hydrateFromQuery() {
  const q = route.query;
  if (typeof q.circle === "string") selectedCircle.value = q.circle;
  if (typeof q.va === "string") selectedVA.value = q.va;
  if (typeof q.tag === "string" && q.tag) selectedTags.value = q.tag.split(",").filter(Boolean);
  if (q.subtitle === "1") subtitleOnly.value = true;
  if (typeof q.lang === "string") language.value = q.lang;
}

onMounted(() => {
  void loadTaxonomies();
  hydrateFromQuery();
  if (composedKeyword.value) void runSearch();
});

async function playWork(work: Work) {
  await player.playWork(settingsStore.value.baseUrl, work.numericId);
}

function openWork(work: Work) {
  router.push({ path: `/work/${work.workNo}` });
}
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <div class="flex items-center justify-between gap-4">
      <h1 class="text-[24px] font-semibold" style="color: var(--text-1)">搜索</h1>
      <ViewToggle :mode="viewMode" @change="setViewMode" />
    </div>

    <div
      class="mt-4 flex max-w-[560px] items-center gap-2 rounded-full px-4 py-2"
      style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
    >
      <SearchIcon :size="16" style="color: var(--text-3)" />
      <input
        v-model="keyword"
        type="search"
        placeholder="作品名 / RJ 号 / 标签 / 社团 / 声优"
        class="w-full bg-transparent text-[14px] outline-none"
        style="color: var(--text-1); border: none"
      />
      <button
        v-if="keyword"
        type="button"
        class="flex items-center"
        aria-label="清空关键词"
        @click="keyword = ''"
      >
        <X :size="13" style="color: var(--text-3)" />
      </button>
    </div>

    <div class="mt-3 flex flex-wrap items-center gap-1.5">
      <button
        v-for="item in tabs"
        :key="item.key"
        type="button"
        class="rounded-full px-3.5 py-1.5 text-[12.5px] transition-colors"
        :style="
          tab === item.key
            ? 'background: rgba(146,119,232,0.14); border: 1px solid rgba(146,119,232,0.45); color: var(--theme-1)'
            : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
        "
        @click="tab = item.key as SearchTab"
      >
        {{ item.label }}
      </button>

      <button
        type="button"
        class="ml-auto flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[12.5px]"
        :style="
          filtersOpen
            ? 'background: rgba(146,119,232,0.14); border: 1px solid rgba(146,119,232,0.45); color: var(--theme-1)'
            : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
        "
        :aria-expanded="filtersOpen"
        @click="filtersOpen = !filtersOpen"
      >
        <SlidersHorizontal :size="13" /> 筛选
        <span v-if="activeChips.length" class="tabular-nums">({{ activeChips.length }})</span>
      </button>
    </div>

    <div
      v-if="filtersOpen"
      class="mt-3 flex flex-col gap-3 rounded-[12px] p-4"
      style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
    >
      <div class="flex flex-wrap items-center gap-2">
        <select
          v-model="language"
          class="rounded-full px-2.5 py-1 text-[12px] outline-none"
          style="background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)"
          aria-label="语言筛选"
        >
          <option v-for="opt in languageOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
        </select>
        <select
          v-model.number="durationMin"
          class="rounded-full px-2.5 py-1 text-[12px] outline-none"
          style="background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)"
          aria-label="最短时长筛选"
        >
          <option :value="0">时长不限</option>
          <option :value="900">≥15 分钟</option>
          <option :value="1800">≥30 分钟</option>
          <option :value="3600">≥60 分钟</option>
        </select>
        <select
          v-model.number="ratingMin"
          class="rounded-full px-2.5 py-1 text-[12px] outline-none"
          style="background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)"
          aria-label="最低评分筛选"
        >
          <option :value="0">评分不限</option>
          <option :value="3">≥3 分</option>
          <option :value="4">≥4 分</option>
          <option :value="4.5">≥4.5 分</option>
        </select>
        <select
          v-model="sortOrder"
          class="rounded-full px-2.5 py-1 text-[12px] outline-none"
          style="background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)"
          aria-label="排序方式"
        >
          <option value="release">最新</option>
          <option value="rate_average_2dp">高分</option>
          <option value="popular">热门</option>
        </select>
        <button
          type="button"
          class="rounded-full px-2.5 py-1 text-[12px]"
          :style="
            subtitleOnly
              ? 'background: rgba(146,119,232,0.14); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.4)'
              : 'background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)'
          "
          @click="subtitleOnly = !subtitleOnly"
        >
          含字幕
        </button>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <select
          class="max-w-[170px] rounded-full px-2.5 py-1 text-[12px] outline-none"
          style="background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)"
          aria-label="添加标签筛选"
          :value="''"
          @change="onTagPick(($event.target as HTMLSelectElement).value, $event)"
        >
          <option value="">添加 Tag…</option>
          <option v-for="item in tagOptions" :key="item.id" :value="item.name">{{ item.name }}</option>
        </select>
        <select
          v-model="selectedCircle"
          class="max-w-[170px] rounded-full px-2.5 py-1 text-[12px] outline-none"
          style="background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)"
          aria-label="按社团筛选"
        >
          <option value="">Circle 不限</option>
          <option v-for="item in circleOptions" :key="item.id" :value="item.name">{{ item.name }}</option>
        </select>
        <select
          v-model="selectedVA"
          class="max-w-[170px] rounded-full px-2.5 py-1 text-[12px] outline-none"
          style="background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)"
          aria-label="按声优筛选"
        >
          <option value="">CV 不限</option>
          <option v-for="item in vaOptions" :key="item.id" :value="item.name">{{ item.name }}</option>
        </select>
        <button
          v-if="selectedTags.length > 1"
          type="button"
          class="rounded-full px-2.5 py-1 text-[11.5px]"
          :style="
            tagMode === 'and'
              ? 'background: rgba(146,119,232,0.14); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.4)'
              : 'background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)'
          "
          @click="tagMode = tagMode === 'and' ? 'or' : 'and'"
        >
          {{ tagMode === "and" ? "同时满足" : "任一满足" }}
        </button>
      </div>
    </div>

    <div v-if="activeChips.length" class="mt-3 flex flex-wrap items-center gap-1.5">
      <span class="text-[11.5px]" style="color: var(--text-3)">已选筛选：</span>
      <button
        v-for="chip in activeChips"
        :key="chip.key"
        type="button"
        class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[11.5px]"
        style="background: rgba(146,119,232,0.14); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.4)"
        :aria-label="`移除筛选 ${chip.label}`"
        @click="chip.clear()"
      >
        {{ chip.label }} <X :size="11" />
      </button>
      <button
        type="button"
        class="text-[11.5px] underline-offset-2 hover:underline"
        style="color: var(--text-3)"
        @click="clearFilters"
      >
        清除筛选
      </button>
    </div>

    <p class="mt-2 text-[12px]" style="color: var(--text-3)">
      <span v-if="rjPattern">已识别为 RJ 号，将直接打开作品详情。</span>
      <span v-else-if="tab === 'all' || tab === 'work'">
        输入 RJ 号可直接跳转作品页；普通关键词走站点搜索。
        <span v-if="total && !rjPattern"> 共 {{ total }} 条结果。</span>
      </span>
      <span v-else>按 {{ taxonomyTab?.label }} 浏览，点击任一条目进入分类结果页。</span>
    </p>

    <p v-if="orSearching" class="mt-1.5 text-[11.5px]" style="color: var(--text-3)">
      「任一满足」会分别检索每个标签的首屏结果后合并去重，最多 {{ selectedTags.length * 30 }} 条，不再翻页。
    </p>

    <!-- CV / Circle / Tag 分类浏览 -->
    <div v-if="taxonomyTab" class="mt-4">
      <EmptyState
        v-if="!taxonomyResults.length"
        title="没有匹配的条目"
        description="换个关键词，或到作品详情页点击标签进入对应分类。"
        :action-label="keyword.trim() ? '清除关键词' : '去发现作品'"
        @action="keyword.trim() ? (keyword = '') : router.push('/discover')"
      />
      <div v-else class="flex flex-wrap gap-1.5">
        <button
          v-for="item in taxonomyResults"
          :key="item.id"
          type="button"
          class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[12.5px] transition-colors hover:brightness-125"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
          @click="openTaxonomy(item)"
        >
          {{ item.name }}
          <span v-if="item.count" class="tabular-nums text-[11px]" style="color: var(--text-3)">{{ item.count }}</span>
        </button>
      </div>
    </div>

    <template v-else>
      <div v-if="!searched && recentSearches.length" class="mt-4 flex flex-wrap items-center gap-2">
        <span class="text-[12px]" style="color: var(--text-3)">最近搜索：</span>
        <button
          v-for="item in recentSearches"
          :key="item"
          type="button"
          class="max-w-[200px] truncate rounded-full px-3 py-1 text-[12px]"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
          @click="useRecent(item)"
        >
          {{ item }}
        </button>
        <button
          type="button"
          class="text-[12px] underline-offset-2 hover:underline"
          style="color: var(--text-3)"
          @click="clearRecent"
        >
          清空
        </button>
      </div>

      <div v-else-if="!searched" class="mt-4 flex flex-col gap-3">
        <p class="text-[12px]" style="color: var(--text-3)">
          还没有搜索记录，试试输入作品名、社团或声优。
        </p>
        <div v-if="suggestedTags.length" class="flex flex-wrap items-center gap-2">
          <span class="text-[12px]" style="color: var(--text-3)">热门标签：</span>
          <button
            v-for="tag in suggestedTags"
            :key="tag.id"
            type="button"
            class="max-w-[160px] truncate rounded-full px-3 py-1 text-[12px] transition-colors"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
            @click="searchTag(tag.name)"
          >
            {{ tag.name }}
          </button>
        </div>
        <button
          type="button"
          class="w-fit rounded-full px-3 py-1 text-[12px]"
          style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
          @click="router.push('/discover')"
        >
          去发现作品
        </button>
      </div>

      <div class="mt-6">
        <ErrorState
          v-if="error && !offline"
          :message="error"
          :action-label="errorAction(error)?.label ?? ''"
          @retry="runSearch()"
          @action="navigateErrorTarget(router, error)"
        />
        <EmptyState
          v-else-if="offline && searched && !loading && visibleWorks.length === 0"
          :title="offlineEmpty.title"
          :description="offlineEmpty.description"
          :action-label="offlineEmpty.actionLabel"
          @action="router.push('/downloads')"
        />
        <EmptyState
          v-else-if="searched && !loading && visibleWorks.length === 0"
          :title="hasAnyFilter ? '当前筛选下没有结果' : '没有匹配结果'"
          :description="
            hasAnyFilter
              ? '可以移除部分筛选条件再试，或换一个关键词。'
              : '检查 RJ 编号是否完整，尝试更短的关键词，或换个语言与关键词。'
          "
          :action-label="hasAnyFilter ? '清除筛选' : '去发现作品'"
          @action="hasAnyFilter ? clearFilters() : router.push('/discover')"
        />
        <template v-else>
          <WorkList
            v-if="viewMode === 'list' && visibleWorks.length"
            :works="visibleWorks"
            :current-id="currentId"
            :playing="playerStore.playing"
            :progress="currentProgress"
            @play="playWork"
            @open="openWork"
          />
          <div v-else-if="loading && viewMode === 'list'" class="mt-3 flex justify-center">
            <span class="text-[12px]" style="color: var(--text-3)">搜索中…</span>
          </div>
          <WorkGrid
            v-else
            :mode="viewMode"
            :works="visibleWorks"
            :loading="loading"
            :current-id="currentId"
            :progress="currentProgress"
            @play="playWork"
            @open="openWork"
          />
          <div v-if="hasMore && !loading" class="mt-6 flex justify-center">
            <button
              type="button"
              class="flex items-center gap-1.5 rounded-full px-4 py-1.5 text-[12.5px] disabled:opacity-60"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
              :disabled="loadingMore"
              @click="loadMore"
            >
              <RefreshCw :size="13" /> {{ loadingMore ? "加载中…" : "加载更多" }}
            </button>
          </div>
        </template>
      </div>
    </template>
  </div>
</template>