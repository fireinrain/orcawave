<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { Dices, RefreshCw, ExternalLink, Waves, Flame, Sparkles, Users, Mic2, Tags } from "@lucide/vue";
import WorkGrid from "../components/ui/WorkGrid.vue";
import WorkList from "../components/ui/WorkList.vue";
import ViewToggle from "../components/ui/ViewToggle.vue";
import EmptyState from "../components/ui/EmptyState.vue";
import ErrorState from "../components/ui/ErrorState.vue";
import { library, player } from "../lib/api";
import { useSettingsStore } from "../stores/settings";
import { usePlayerStore } from "../stores/player";
import { setViewMode, viewMode } from "../lib/viewMode";
import { recommenderUuid } from "../lib/recommender";
import type { TaxonomyItem } from "../lib/types";
import type { Work } from "../lib/types";
import { userMessage, navigateErrorTarget, errorAction } from "../lib/errors";
import { offline, offlineEmpty } from "../lib/network";

const router = useRouter();
const settingsStore = useSettingsStore();
const playerStore = usePlayerStore();

const works = ref<Work[]>([]);
const loading = ref(true);
const loadingMore = ref(false);
const error = ref("");
const page = ref(1);
const hasMore = ref(false);
type OrderKey =
  | "recommend"
  | "create_date"
  | "release"
  | "rate_average_2dp"
  | "popular"
  | "dl_count"
  | "review_count";

const ORDER_KEY = "orcawave.discoverOrder";

const ORDER_KEYS: OrderKey[] = [
  "recommend",
  "create_date",
  "release",
  "rate_average_2dp",
  "popular",
  "dl_count",
  "review_count",
];

function loadOrder(): OrderKey {
  try {
    const raw = localStorage.getItem(ORDER_KEY);
    return ORDER_KEYS.includes(raw as OrderKey) ? (raw as OrderKey) : "create_date";
  } catch {
    return "create_date";
  }
}

const order = ref<OrderKey>(loadOrder());

const currentId = computed(() => playerStore.state.WorkID);
const currentProgress = computed(() => {
  const total = playerStore.state.Duration;
  if (!total || total <= 0) return 0;
  return (playerStore.state.Position / total) * 100;
});

const orderTabs = [
  { key: "recommend", label: "推荐" },
  { key: "create_date", label: "最近收录" },
  { key: "release", label: "最新发布" },
  { key: "rate_average_2dp", label: "高分" },
  { key: "popular", label: "热门" },
  { key: "dl_count", label: "销量" },
  { key: "review_count", label: "评论" },
] as const;

// 规格书 §6.2：顶部快捷筛选只有三个入口——热门、最新、随机。
const quickTabs = [
  { key: "popular", label: "热门", icon: Flame },
  { key: "release", label: "最新", icon: Sparkles },
  { key: "random", label: "随机", icon: Dices },
] as const;

type QuickKey = (typeof quickTabs)[number]["key"];

const quickActive = computed<QuickKey | "">(() => {
  if (order.value === "popular") return "popular";
  if (order.value === "release") return "release";
  return "";
});

const taxonomyEntries = ref<{ kind: "circle" | "va" | "tag"; label: string; icon: unknown; items: TaxonomyItem[] }[]>([]);

async function loadTaxonomyEntries() {
  try {
    const [tags, circles, vas] = await library.taxonomies(settingsStore.value.baseUrl);
    taxonomyEntries.value = [
      { kind: "circle", label: "社团", icon: Users, items: circles.slice(0, 6) },
      { kind: "va", label: "声优", icon: Mic2, items: vas.slice(0, 6) },
      { kind: "tag", label: "标签", icon: Tags, items: tags.slice(0, 6) },
    ];
  } catch {
    taxonomyEntries.value = [];
  }
}

function openTaxonomy(kind: string, item: TaxonomyItem) {
  router.push({ path: `/category/${kind}/${item.id}`, query: { name: item.name } });
}

async function onQuick(key: QuickKey) {
  if (key === "random") {
    await playRandom();
    return;
  }
  await changeOrder(key);
}

const currentOrderLabel = computed(
  () => orderTabs.find((tab) => tab.key === order.value)?.label ?? "最近收录",
);

const RANDOM_KEY = "orcawave.randomFilter";

type RandomFilter = { scope: "all" | "favorites"; subtitleOnly: boolean; maxDuration: number };

const defaultRandomFilter: RandomFilter = { scope: "all", subtitleOnly: false, maxDuration: 0 };

function loadRandomFilter(): RandomFilter {
  try {
    const raw = localStorage.getItem(RANDOM_KEY);
    if (!raw) return { ...defaultRandomFilter };
    const parsed = JSON.parse(raw) as Partial<RandomFilter>;
    return {
      scope: parsed.scope === "favorites" ? "favorites" : "all",
      subtitleOnly: Boolean(parsed.subtitleOnly),
      maxDuration: [0, 15, 30, 60].includes(Number(parsed.maxDuration)) ? Number(parsed.maxDuration) : 0,
    };
  } catch {
    return { ...defaultRandomFilter };
  }
}

const randomFilter = ref<RandomFilter>(loadRandomFilter());
const randomBusy = ref(false);
const randomNotice = ref("");
const lastRandom = ref<Work | null>(null);
const showReroll = ref(false);
const randomSeed = ref("");
const randomPage = ref(1);
let rerollTimer: number | undefined;

function saveRandomFilter() {
  try {
    localStorage.setItem(RANDOM_KEY, JSON.stringify(randomFilter.value));
  } catch {
    // 存储不可用时仅保留内存状态
  }
}

function patchRandom(patch: Partial<RandomFilter>) {
  randomFilter.value = { ...randomFilter.value, ...patch };
  saveRandomFilter();
  // 筛选条件变了，旧 seed 与上一部结果都不再适用，清掉以免误导。
  resetRandomState();
}

function resetRandomState() {
  randomSeed.value = "";
  randomPage.value = 1;
  lastRandom.value = null;
  showReroll.value = false;
  randomNotice.value = "";
  window.clearTimeout(rerollTimer);
}

const durationOptions = [
  { value: 0, label: "时长不限" },
  { value: 15, label: "≤15 分钟" },
  { value: 30, label: "≤30 分钟" },
  { value: 60, label: "≤60 分钟" },
];

async function load(reset = true) {
  if (reset) {
    page.value = 1;
    loading.value = true;
  } else {
    loadingMore.value = true;
  }
  error.value = "";
  try {
    const result =
      order.value === "recommend"
        ? await library.recommend(settingsStore.value.baseUrl, recommenderUuid, "", page.value, 20)
        : order.value === "popular"
          ? await library.popular(settingsStore.value.baseUrl, "", page.value, 20)
          : await library.listWorks(settingsStore.value.baseUrl, page.value, 20, order.value, "desc");
    works.value = reset ? result.works : [...works.value, ...result.works];
    hasMore.value = result.hasMore;
  } catch (err) {
    error.value = userMessage(err);
    if (reset) works.value = [];
  } finally {
    loading.value = false;
    loadingMore.value = false;
  }
}

async function loadMore() {
  if (!hasMore.value || loadingMore.value) return;
  page.value += 1;
  await load(false);
}

async function changeOrder(next: OrderKey) {
  if (order.value === next && works.value.length) return;
  order.value = next;
  try {
    localStorage.setItem(ORDER_KEY, next);
  } catch {
    // 存储不可用时仅保留内存状态
  }
  await load();
}

// 上游 order=random 支持 seed：同 seed 的集合稳定，翻页即得到该种子下的下一部。
// 因此「同种子重抽」= seed 不变、page+1；「换一批」= 换 seed、page 归 1。
function newSeed(): string {
  return Math.floor(Math.random() * 1_000_000_000).toString();
}

const isUpstreamRandom = computed(() => {
  const filter = randomFilter.value;
  return filter.scope === "all" && !filter.subtitleOnly && filter.maxDuration === 0;
});

async function pickCandidate(nextPage: number, excludeId = 0): Promise<Work | null> {
  const filter = randomFilter.value;
  const baseUrl = settingsStore.value.baseUrl;

  if (isUpstreamRandom.value) {
    return await library.randomWork(baseUrl, randomSeed.value, nextPage);
  }

  const pool: Work[] = [];
  if (filter.scope === "favorites") {
    const res = await library.favorites(baseUrl, 1, 60);
    pool.push(...res.works);
  } else {
    for (let p = 1; p <= 3; p += 1) {
      const res = await library.listWorks(baseUrl, p, 30, "release", "desc", filter.subtitleOnly);
      pool.push(...res.works);
      if (!res.hasMore) break;
    }
  }

  const candidates = pool.filter((work) => {
    if (filter.subtitleOnly && !work.hasSubtitle) return false;
    if (filter.maxDuration && (work.durationSec || 0) > filter.maxDuration * 60) return false;
    return true;
  });
  if (!candidates.length) return null;

  // 本地候选池不依赖 seed，因此排除上一部，避免「同种子下一部」原地打转。
  const remaining = candidates.length > 1 ? candidates.filter((w) => w.numericId !== excludeId) : candidates;
  return remaining[Math.floor(Math.random() * remaining.length)];
}

async function playRandom(newBatch = true) {
  if (randomBusy.value) return;
  randomBusy.value = true;
  randomNotice.value = "";
  const upstreamRandom = isUpstreamRandom.value;
  if (newBatch || !randomSeed.value) {
    randomSeed.value = newSeed();
    randomPage.value = 1;
  } else if (upstreamRandom) {
    // 只有上游随机模式能用 seed 翻页取下一部；本地候选池改由 excludeId 去重。
    randomPage.value += 1;
  }
  try {
    const work = await pickCandidate(randomPage.value, lastRandom.value?.numericId ?? 0);
    if (!work) {
      randomNotice.value = "当前筛选下没有可播放的作品，试试放宽条件。";
      return;
    }
    await player.playWork(settingsStore.value.baseUrl, work.numericId);
    lastRandom.value = work;
    showReroll.value = true;
    window.clearTimeout(rerollTimer);
    rerollTimer = window.setTimeout(() => (showReroll.value = false), 10000);
  } catch (err) {
    randomNotice.value = userMessage(err);
  } finally {
    randomBusy.value = false;
  }
}

async function rerollSameSeed() {
  await playRandom(false);
}

async function playWork(work: Work) {
  await player.playWork(settingsStore.value.baseUrl, work.numericId);
}

function openWork(work: Work) {
  router.push({ path: `/work/${work.workNo}` });
}

function openLastRandom() {
  if (!lastRandom.value) return;
  openWork(lastRandom.value);
}

onMounted(() => {
  void load();
  void loadTaxonomyEntries();
});
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <section
      class="relative overflow-hidden rounded-[16px]"
      style="
        border: 1px solid var(--stroke);
        background:
          radial-gradient(120% 140% at 0% 0%, rgba(146, 119, 232, 0.16) 0%, rgba(165, 141, 240, 0.06) 38%, transparent 72%),
          var(--bg-elev-1);
      "
    >
      <div class="flex flex-wrap items-end justify-between gap-4 px-6 py-5">
        <div class="min-w-0">
          <p class="text-[10.5px] font-medium uppercase tracking-[0.22em]" style="color: var(--text-3)">
            OrcaWave · Discover
          </p>
          <h1 class="mt-1.5 text-[27px] font-semibold leading-tight" style="color: var(--text-1)">发现</h1>
          <p class="mt-1.5 text-[12.5px]" style="color: var(--text-3)">
            按发布、评分、销量与评论热度浏览站点作品，随时一键随机开播。
          </p>
        </div>
        <div class="flex items-center gap-2 text-[11px]" style="color: var(--text-3)">
          <span
            class="flex items-center gap-1 rounded-full px-2.5 py-1"
            style="background: rgba(255, 255, 255, 0.06); border: 1px solid var(--stroke)"
          >
            <Waves :size="11" /> {{ works.length }} 部已加载
          </span>
          <span
            class="flex items-center gap-1 rounded-full px-2.5 py-1"
            style="background: rgba(255, 255, 255, 0.06); border: 1px solid var(--stroke)"
          >
            {{ currentOrderLabel }}
          </span>
        </div>
      </div>
    </section>

    <div class="mt-4 flex flex-wrap items-center gap-1.5">
      <button
        v-for="item in quickTabs"
        :key="item.key"
        type="button"
        class="flex items-center gap-1.5 rounded-full px-3.5 py-1.5 text-[13px] transition-colors disabled:opacity-60"
        :style="
          quickActive === item.key
            ? 'background: rgba(146,119,232,0.14); border: 1px solid rgba(146,119,232,0.45); color: var(--theme-1)'
            : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
        "
        :disabled="item.key === 'random' && randomBusy"
        @click="onQuick(item.key)"
      >
        <component :is="item.icon" :size="13" /> {{ item.label }}
      </button>
    </div>

    <div v-if="taxonomyEntries.some((entry) => entry.items.length)" class="mt-3 flex flex-col gap-2">
      <div
        v-for="entry in taxonomyEntries"
        :key="entry.kind"
        class="flex flex-wrap items-center gap-1.5"
      >
        <span class="flex items-center gap-1 text-[11.5px]" style="color: var(--text-3)">
          <component :is="entry.icon" :size="11" /> {{ entry.label }}
        </span>
        <button
          v-for="item in entry.items"
          :key="item.id"
          type="button"
          class="rounded-full px-2.5 py-1 text-[11.5px] transition-colors hover:brightness-125"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
          @click="openTaxonomy(entry.kind, item)"
        >
          {{ item.name }}
        </button>
      </div>
    </div>

    <div class="mt-4 flex flex-wrap items-center gap-2">
      <div
        class="flex items-center gap-1 overflow-x-auto rounded-full p-1"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
      >
        <button
          v-for="tab in orderTabs"
          :key="tab.key"
          type="button"
          class="shrink-0 rounded-full px-3 py-1 text-[12.5px] transition-colors"
          :style="
            order === tab.key
              ? 'background: rgba(146,119,232,0.14); color: var(--theme-1)'
              : 'color: var(--text-3)'
          "
          @click="changeOrder(tab.key)"
        >
          {{ tab.label }}
        </button>
      </div>
      <ViewToggle class="ml-auto" :mode="viewMode" @change="setViewMode" />
    </div>

    <section
      class="mt-4 rounded-[13px] p-4"
      style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
    >
      <div class="flex flex-wrap items-center gap-3">
        <div class="flex items-center gap-2">
          <span
            class="flex h-8 w-8 items-center justify-center rounded-full"
            style="background: rgba(146,119,232,0.12); color: var(--theme-1)"
          >
            <Dices :size="15" />
          </span>
          <div>
            <p class="text-[13.5px]" style="color: var(--text-1)">随机来一部</p>
            <p class="text-[11.5px]" style="color: var(--text-3)">
              今晚不知道听什么？先选池，再随机开播。
              <span style="color: var(--text-2)">
                （{{ isUpstreamRandom ? "服务端随机" : "本页随机" }}）
              </span>
            </p>
          </div>
        </div>

        <div class="ml-auto flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="rounded-full px-2.5 py-1 text-[11.5px]"
            :style="
              randomFilter.scope === 'all'
                ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                : 'background: var(--bg-elev-2); color: var(--text-3); border: 1px solid var(--stroke)'
            "
            @click="patchRandom({ scope: 'all' })"
          >
            全部作品
          </button>
          <button
            type="button"
            class="rounded-full px-2.5 py-1 text-[11.5px]"
            :style="
              randomFilter.scope === 'favorites'
                ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                : 'background: var(--bg-elev-2); color: var(--text-3); border: 1px solid var(--stroke)'
            "
            @click="patchRandom({ scope: 'favorites' })"
          >
            仅收藏
          </button>
          <button
            type="button"
            class="rounded-full px-2.5 py-1 text-[11.5px]"
            :style="
              randomFilter.subtitleOnly
                ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                : 'background: var(--bg-elev-2); color: var(--text-3); border: 1px solid var(--stroke)'
            "
            @click="patchRandom({ subtitleOnly: !randomFilter.subtitleOnly })"
          >
            仅含字幕
          </button>
          <select
            :value="randomFilter.maxDuration"
            class="rounded-full px-2.5 py-1 text-[11.5px] outline-none"
            style="background: var(--bg-elev-2); color: var(--text-2); border: 1px solid var(--stroke)"
            aria-label="随机时长上限"
            @change="patchRandom({ maxDuration: Number(($event.target as HTMLSelectElement).value) })"
          >
            <option v-for="opt in durationOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </option>
          </select>
        </div>
      </div>

      <div class="mt-3 flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="flex items-center gap-1.5 rounded-full px-4 py-1.5 text-[12.5px] disabled:opacity-60"
          style="background: var(--grad); color: #fff"
          :disabled="randomBusy"
          @click="playRandom()"
        >
          <Dices :size="13" />
          {{ randomBusy ? "抽取中…" : "随机开播" }}
        </button>
        <span v-if="randomNotice" class="text-[11.5px]" style="color: var(--warn)">{{ randomNotice }}</span>
      </div>

      <div
        v-if="showReroll && lastRandom"
        class="mt-3 flex items-center gap-2 rounded-[9px] px-3 py-2"
        style="background: var(--bg-elev-2); border: 1px solid var(--stroke)"
      >
        <span class="min-w-0 flex-1 truncate text-[12px]" style="color: var(--text-2)">
          正在播放：{{ lastRandom.title }}
          <span v-if="randomSeed && isUpstreamRandom" class="ml-1.5 text-[11px]" style="color: var(--text-3)">
            种子 {{ randomSeed }}
          </span>
        </span>
        <button type="button" class="text-[12px]" style="color: var(--theme-1)" @click="rerollSameSeed">
          {{ isUpstreamRandom ? "同种子下一部" : "再抽一部" }}
        </button>
        <button type="button" class="text-[12px]" style="color: var(--text-2)" @click="playRandom()">
          换一批
        </button>
        <button type="button" class="flex items-center gap-1 text-[12px]" style="color: var(--text-3)" @click="openLastRandom">
          <ExternalLink :size="11" /> 打开详情
        </button>
      </div>
    </section>

    <div class="mt-6">
      <ErrorState
        v-if="error && !offline"
        :message="error"
        :action-label="errorAction(error)?.label ?? ''"
        @retry="load()"
        @action="navigateErrorTarget(router, error)"
      />
      <EmptyState
        v-else-if="offline && !loading && works.length === 0"
        :title="offlineEmpty.title"
        :description="offlineEmpty.description"
        :action-label="offlineEmpty.actionLabel"
        @action="router.push('/downloads')"
      />
      <EmptyState
        v-else-if="!loading && works.length === 0"
        title="还没有内容"
        description="换个排序或稍后重试，也可能是站点暂时不可达。"
        action-label="重新加载"
        @action="load()"
      />
      <WorkList
        v-else-if="viewMode === 'list'"
        :works="works"
        :current-id="currentId"
        :playing="playerStore.playing"
        :progress="currentProgress"
        @play="playWork"
        @open="openWork"
      />
      <WorkGrid
        v-else
        :mode="viewMode"
        :works="works"
        :loading="loading"
        :current-id="currentId"
        :progress="currentProgress"
        @play="playWork"
        @open="openWork"
      />
      <div v-if="loading && viewMode === 'list'" class="mt-3 flex justify-center">
        <span class="text-[12px]" style="color: var(--text-3)">加载中…</span>
      </div>
      <div v-if="hasMore && !loading" class="mt-6 flex justify-center">
        <button
          type="button"
          class="flex items-center gap-1.5 rounded-full px-4 py-1.5 text-[12.5px] disabled:opacity-60"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
          :disabled="loadingMore"
          @click="loadMore"
        >
          <RefreshCw :size="13" />
          {{ loadingMore ? "加载中…" : "加载更多" }}
        </button>
      </div>
    </div>
  </div>
</template>