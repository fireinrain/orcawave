<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { Play, Heart, Download, Subtitles, Clock3, Radio, Waves, FolderPlus, MoreHorizontal, Copy, ExternalLink, ListPlus, Bookmark, ChevronDown, Check, Star, X, Flag } from "@lucide/vue";
import ErrorState from "../components/ui/ErrorState.vue";
import SkeletonCard from "../components/ui/SkeletonCard.vue";
import TrackRow from "../components/ui/TrackRow.vue";
import PlaylistDialog from "../components/ui/PlaylistDialog.vue";
import { downloads, library, player } from "../lib/api";
import { useSettingsStore } from "../stores/settings";
import { usePlayerStore } from "../stores/player";
import { formatDuration } from "../lib/format";
import { recommenderUuid } from "../lib/recommender";
import type { EditionEntry, ProgressOption, RankEntry, Track, Work } from "../lib/types";
import { userMessage, navigateErrorTarget, errorAction } from "../lib/errors";

const props = defineProps<{ rj: string }>();
const router = useRouter();
const settingsStore = useSettingsStore();
const playerStore = usePlayerStore();

const work = ref<Work | null>(null);
const tracks = ref<Track[]>([]);
const loading = ref(true);
const error = ref("");
const activeTab = ref<"tracks" | "subtitles" | "meta">("tracks");
const favorite = ref(false);
const favoriteBusy = ref(false);
const favoriteError = ref("");
const downloadNotice = ref("");
const playlistOpen = ref(false);
const playlistNotice = ref("");
const qualityNotice = ref("");
const queueNotice = ref("");
const moreOpen = ref(false);
const progressOpen = ref(false);
const progressOptions = ref<ProgressOption[]>([]);
const progressBusy = ref(false);
const progressNotice = ref("");
const reviewOpen = ref(false);
const reviewBusy = ref(false);
const reviewNotice = ref("");
const reviewRating = ref(0);
const reviewText = ref("");
const reviewProgress = ref("");
const neighbors = ref<Work[]>([]);
const neighborsLoading = ref(false);
const editionNotice = ref("");

const numericId = computed(() => {
  const digits = props.rj.replace(/^rj/i, "").replace(/[^0-9]/g, "");
  return Number(digits) || 0;
});

const totalDuration = computed(() =>
  tracks.value.reduce((sum, t) => sum + (t.durationSec || 0), 0),
);

const activeIndex = computed(() => {
  if (playerStore.state.WorkID !== work.value?.id) return -1;
  return playerStore.state.QueueIndex;
});

const subtitleTracks = computed(() => tracks.value.filter((t) => t.subtitleUrl));

const hasDownloadable = computed(() => tracks.value.some((t) => t.downloadUrl));

const LANG_LABELS: Record<string, string> = {
  CHI_HANS: "简体中文",
  CHI_HANT: "繁体中文",
  JPN: "日文",
  ENG: "英文",
  KOR: "韩文",
};

function langLabel(lang: string): string {
  return LANG_LABELS[lang] ?? lang;
}

const RANK_LABELS: Record<string, string> = {
  day: "日榜",
  week: "周榜",
  month: "月榜",
  quarter: "季榜",
  year: "年榜",
};

function rankLabel(entry: RankEntry): string {
  const term = RANK_LABELS[entry.term] ?? entry.term;
  return entry.category ? `${term}·${entry.category}` : term;
}

function formatCount(n: number): string {
  if (n >= 10000) return `${(n / 10000).toFixed(1)}w`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return String(n);
}

// 上游 language_editions 只列出其它语言版本，本体不在其中，
// 因此这里把当前作品补进去，让版本条能完整表达「当前 + 其它」。
const editionOptions = computed(() => {
  const current = work.value;
  if (!current) return [];
  const list = [...(current.editions ?? [])];
  if (!list.some((e) => e.workNo === current.workNo)) {
    list.unshift({ lang: "", label: "当前版本", workNo: current.workNo });
  }
  return list;
});

function switchEdition(ed: EditionEntry) {
  if (!ed.workNo || ed.workNo === work.value?.workNo) return;
  const playingOldEdition = playerStore.state.WorkID === work.value?.id && playerStore.state.Playing;
  const numeric = ed.workNo.replace(/^RJ/i, "");
  if (playingOldEdition) {
    editionNotice.value = "已切换到新版本曲目，当前播放未中断；如需播放新版本请点击「播放全部」。";
    window.setTimeout(() => (editionNotice.value = ""), 4000);
  }
  router.push({ path: `/work/${numeric}` });
}

const losslessCount = computed(() => tracks.value.filter((t) => t.variant === "lossless").length);

const preferLossless = computed({
  get: () => settingsStore.value.preferLossless,
  set: (next: boolean) => void applyQuality(next),
});

function subtitleFormat(url: string): string {
  const clean = url.split("?")[0];
  const ext = clean.slice(clean.lastIndexOf(".") + 1).toLowerCase();
  return ext || "txt";
}

async function applyQuality(next: boolean) {
  qualityNotice.value = "";
  try {
    await settingsStore.update({ preferLossless: next });
    qualityNotice.value = next
      ? "已切换为原声音质，下次播放该作品时生效。"
      : "已切换为压缩音质，下次播放该作品时生效。";
    window.setTimeout(() => (qualityNotice.value = ""), 3000);
  } catch (err) {
    qualityNotice.value = userMessage(err);
  }
}

async function load() {
  loading.value = true;
  error.value = "";
  favoriteError.value = "";
  try {
    work.value = await library.getWork(settingsStore.value.baseUrl, numericId.value);
    tracks.value = await library.getTracks(settingsStore.value.baseUrl, numericId.value);
  } catch (err) {
    error.value = userMessage(err);
  } finally {
    loading.value = false;
  }
  void refreshFavorite();
  void loadNeighbors();
}

async function loadNeighbors() {
  if (!numericId.value) return;
  neighborsLoading.value = true;
  try {
    const page = await library.neighbors(settingsStore.value.baseUrl, String(numericId.value), 1, 12);
    neighbors.value = page.works;
  } catch {
    neighbors.value = [];
  } finally {
    neighborsLoading.value = false;
  }
}

async function refreshFavorite() {
  if (!numericId.value) return;
  try {
    const status = await library.favoriteStatus(settingsStore.value.baseUrl, numericId.value);
    favorite.value = status.favorite;
  } catch {
    favorite.value = false;
  }
}

async function toggleFavorite() {
  if (!numericId.value || favoriteBusy.value) return;
  favoriteBusy.value = true;
  favoriteError.value = "";
  const next = !favorite.value;
  favorite.value = next;
  try {
    await library.setFavorite(settingsStore.value.baseUrl, numericId.value, next);
  } catch (err) {
    favorite.value = !next;
    favoriteError.value = userMessage(err);
  } finally {
    favoriteBusy.value = false;
  }
}

function openTaxonomy(kind: string, id: string, name: string) {
  router.push({ path: `/category/${kind}/${id}`, query: { name } });
}

function onPlaylistSaved() {
  playlistNotice.value = "已加入播放列表";
  window.setTimeout(() => (playlistNotice.value = ""), 2600);
}

const feedbackNotice = ref("");

// 实测：站点「反馈」按钮本身只走 Sentry 上报，没有后端工单接口；
// 真正落到推荐系统的是 /api/recommender/feedback 的收听行为事件。
// 这里如实提供「反馈问题」入口，把当前作品的 open-detail 事件上报给推荐系统。
async function sendFeedback() {
  if (!work.value) return;
  moreOpen.value = false;
  feedbackNotice.value = "正在提交反馈…";
  try {
    await library.feedback(settingsStore.value.baseUrl, "open-detail", work.value.id, recommenderUuid);
    feedbackNotice.value = "已提交反馈，感谢你的反馈。";
  } catch (err) {
    feedbackNotice.value = `反馈提交失败：${userMessage(err)}`;
  }
  window.setTimeout(() => (feedbackNotice.value = ""), 3200);
}

async function requestDownload(trackIds: string[] = []) {
  // §13.4：只有来源确实提供下载地址时才创建任务，任务交由下载页统一管理，
  // 使用临时文件 + 校验 + 原子重命名，避免把播放缓冲当作用户下载文件。
  if (!work.value) return;
  const targets = trackIds.length ? tracks.value.filter((t) => trackIds.includes(t.id)) : tracks.value;
  const downloadable = targets.filter((t) => t.downloadUrl);
  if (!downloadable.length) {
    downloadNotice.value = "当前作品暂无可下载的音频文件。";
    window.setTimeout(() => (downloadNotice.value = ""), 2600);
    return;
  }
  try {
    const queued = await downloads.enqueueWork(
      settingsStore.value.baseUrl,
      work.value.numericId,
      trackIds.length ? downloadable.map((t) => t.id) : [],
    );
    downloadNotice.value = queued
      ? `已加入下载队列 ${queued} 个音轨，可在「下载」页查看进度。`
      : "没有可排队的音轨。";
  } catch (err) {
    downloadNotice.value = `创建下载任务失败：${userMessage(err)}`;
  }
  window.setTimeout(() => (downloadNotice.value = ""), 3600);
}

async function downloadTrack(index: number) {
  const track = tracks.value[index];
  if (!track) return;
  await requestDownload([track.id]);
}

async function playAll() {
  if (!work.value) return;
  await player.playWork(settingsStore.value.baseUrl, work.value.numericId);
}

async function playTrack(index: number) {
  if (!work.value) return;
  if (playerStore.state.WorkID !== work.value.id) {
    await player.playWork(settingsStore.value.baseUrl, work.value.numericId);
    return;
  }
  await player.playIndex(index);
}

const selectedTrack = ref(-1);

function selectTrack(index: number) {
  selectedTrack.value = selectedTrack.value === index ? -1 : index;
}

function showTrackSubtitle(index: number) {
  activeTab.value = "subtitles";
  selectedTrack.value = index;
}

async function insertNextTrack(index: number) {
  if (!work.value) return;
  try {
    await player.insertNextWorkTrack(settingsStore.value.baseUrl, work.value.numericId, index);
    queueNotice.value = "已插入到下一首";
    window.setTimeout(() => (queueNotice.value = ""), 2400);
  } catch (err) {
    queueNotice.value = userMessage(err);
  }
}

async function queueTrack(index: number) {
  if (!work.value) return;
  try {
    await player.appendWorkTrack(settingsStore.value.baseUrl, work.value.numericId, index);
    queueNotice.value = "已加入队列";
    window.setTimeout(() => (queueNotice.value = ""), 2400);
  } catch (err) {
    queueNotice.value = userMessage(err);
  }
}

function toggleMore() {
  moreOpen.value = !moreOpen.value;
}

function toggleProgress() {
  progressOpen.value = !progressOpen.value;
}

function closeProgress() {
  progressOpen.value = false;
}

function showProgressNotice(text: string) {
  progressNotice.value = text;
  window.setTimeout(() => (progressNotice.value = ""), 2400);
}

async function loadProgressOptions() {
  try {
    progressOptions.value = await library.progressOptions();
  } catch {
    progressOptions.value = [];
  }
}

function progressLabel(value: string): string {
  return progressOptions.value.find((o) => o.value === value)?.label ?? "";
}

async function markProgress(value: string) {
  if (!work.value || progressBusy.value) return;
  progressBusy.value = true;
  closeProgress();
  try {
    await library.updateReview(settingsStore.value.baseUrl, {
      workId: work.value.numericId,
      rating: null,
      reviewText: null,
      progress: value,
    });
    work.value.progress = value;
    work.value.progressLabel = progressLabel(value);
    showProgressNotice(`已标记为「${progressLabel(value)}」`);
  } catch (err) {
    showProgressNotice(userMessage(err));
  } finally {
    progressBusy.value = false;
  }
}

async function clearProgress() {
  if (!work.value || progressBusy.value) return;
  progressBusy.value = true;
  closeProgress();
  try {
    await library.clearReview(settingsStore.value.baseUrl, work.value.numericId);
    work.value.progress = "";
    work.value.progressLabel = "";
    showProgressNotice("已删除标记");
  } catch (err) {
    showProgressNotice(userMessage(err));
  } finally {
    progressBusy.value = false;
  }
}

function closeMore() {
  moreOpen.value = false;
}

function openReview() {
  if (!work.value) return;
  reviewRating.value = Math.round(work.value.myRating || 0);
  reviewText.value = work.value.reviewText || "";
  reviewProgress.value = work.value.progress || "";
  reviewNotice.value = "";
  reviewOpen.value = true;
}

function closeReview() {
  if (reviewBusy.value) return;
  reviewOpen.value = false;
}

function setReviewRating(value: number) {
  reviewRating.value = reviewRating.value === value ? 0 : value;
}

async function saveReview() {
  if (!work.value || reviewBusy.value) return;
  reviewBusy.value = true;
  reviewNotice.value = "";
  try {
    await library.updateReview(settingsStore.value.baseUrl, {
      workId: work.value.numericId,
      rating: reviewRating.value > 0 ? reviewRating.value : 0,
      reviewText: reviewText.value.trim(),
      progress: reviewProgress.value,
    });
    work.value.myRating = reviewRating.value;
    work.value.reviewText = reviewText.value.trim();
    work.value.progress = reviewProgress.value;
    work.value.progressLabel = reviewProgress.value ? progressLabel(reviewProgress.value) : "";
    reviewOpen.value = false;
    showProgressNotice("已保存我的评论");
  } catch (err) {
    reviewNotice.value = userMessage(err);
  } finally {
    reviewBusy.value = false;
  }
}

async function deleteReview() {
  if (!work.value || reviewBusy.value) return;
  reviewBusy.value = true;
  reviewNotice.value = "";
  try {
    await library.clearReview(settingsStore.value.baseUrl, work.value.numericId);
    work.value.myRating = 0;
    work.value.reviewText = "";
    work.value.progress = "";
    work.value.progressLabel = "";
    reviewOpen.value = false;
    showProgressNotice("已删除标记");
  } catch (err) {
    reviewNotice.value = userMessage(err);
  } finally {
    reviewBusy.value = false;
  }
}

async function copyWorkNo() {
  const text = work.value?.workNo || `RJ${String(numericId.value).padStart(8, "0")}`;
  try {
    await navigator.clipboard.writeText(text);
    queueNotice.value = `已复制 ${text}`;
    window.setTimeout(() => (queueNotice.value = ""), 2400);
  } catch {
    queueNotice.value = "复制失败，请手动复制";
  }
  closeMore();
}

async function openInBrowser() {
  const url = `${settingsStore.value.baseUrl.replace(/\/+$/, "")}/work/${numericId.value}`;
  try {
    const { Browser } = await import("@wailsio/runtime");
    await Browser.OpenURL(url);
  } catch {
    queueNotice.value = "无法打开浏览器";
  }
  closeMore();
}

async function addWholeWorkToQueue() {
  try {
    const size = await player.appendQueue(settingsStore.value.baseUrl, numericId.value);
    queueNotice.value = `已加入队列，共 ${size} 轨`;
    window.setTimeout(() => (queueNotice.value = ""), 2400);
  } catch (err) {
    queueNotice.value = userMessage(err);
  }
  closeMore();
}

function closeAllMenus() {
  closeMore();
  closeProgress();
}

onMounted(() => {
  load();
  void loadProgressOptions();
  window.addEventListener("click", closeAllMenus);
});
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <ErrorState
      v-if="error"
      :message="error"
      :action-label="errorAction(error)?.label ?? ''"
      @retry="load()"
      @action="navigateErrorTarget(router, error)"
    />

    <template v-else>
      <div v-if="loading" class="flex gap-6">
        <div class="w-[200px] shrink-0">
          <SkeletonCard />
        </div>
        <div class="flex-1">
          <SkeletonCard />
        </div>
      </div>

      <template v-else-if="work">
        <div class="flex flex-col gap-5 min-[1040px]:flex-row min-[1040px]:gap-6">
          <div
            class="h-[180px] w-[180px] shrink-0 overflow-hidden rounded-[11px] min-[1040px]:h-[200px] min-[1040px]:w-[200px]"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
          >
            <img v-if="work.coverUrl" :src="work.coverUrl" :alt="work.title" class="h-full w-full object-cover" />
          </div>

          <div class="min-w-0 flex-1">
            <button
              type="button"
              class="inline-flex items-center gap-1 rounded text-[12px] uppercase tracking-wider transition-colors"
              style="color: var(--text-3)"
              :aria-label="`复制 ${work.workNo}`"
              title="点击复制 RJ 号"
              @click="copyWorkNo"
            >
              {{ work.workNo }}
              <Copy :size="11" />
            </button>
            <h1 class="mt-1 line-clamp-3 text-[27px] font-semibold leading-snug" style="color: var(--text-1)">
              {{ work.title }}
            </h1>
            <div class="mt-2 flex flex-wrap items-center gap-1.5 text-[13px]" style="color: var(--text-2)">
              <button
                v-if="work.circle && work.circleId"
                type="button"
                class="rounded-full px-2 py-0.5 text-[12px] transition-colors"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
                @click="openTaxonomy('circle', work.circleId, work.circle)"
              >
                {{ work.circle }}
              </button>
              <span v-else-if="work.circle">{{ work.circle }}</span>
              <button
                v-for="va in work.vaItems ?? []"
                :key="va.id"
                type="button"
                class="rounded-full px-2 py-0.5 text-[12px] transition-colors"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
                @click="openTaxonomy('va', va.id, va.name)"
              >
                {{ va.name }}
              </button>
            </div>

            <div class="mt-3 flex flex-wrap items-center gap-2 text-[11px]" style="color: var(--text-3)">
              <span class="flex items-center gap-1 rounded-full px-2 py-0.5" style="background: var(--bg-elev-1)">
                <Clock3 :size="11" /> {{ formatDuration(totalDuration) }}
              </span>
              <span class="rounded-full px-2 py-0.5" style="background: var(--bg-elev-1)">
                {{ tracks.length }} 轨
              </span>
              <span v-if="work.hasSubtitle" class="flex items-center gap-1 rounded-full px-2 py-0.5" style="background: var(--bg-elev-1)">
                <Subtitles :size="11" /> 含字幕
              </span>
              <span v-if="work.rating" class="rounded-full px-2 py-0.5" style="background: var(--bg-elev-1)">
                ★ {{ work.rating.toFixed(1) }}
                <span v-if="work.rateCount" style="color: var(--text-3)">({{ work.rateCount }})</span>
              </span>
              <span v-if="work.dlCount" class="flex items-center gap-1 rounded-full px-2 py-0.5" style="background: var(--bg-elev-1)">
                <Download :size="11" /> {{ formatCount(work.dlCount) }}
              </span>
              <span v-if="work.reviewCount" class="rounded-full px-2 py-0.5" style="background: var(--bg-elev-1)">
                {{ formatCount(work.reviewCount) }} 条评论
              </span>
              <span class="rounded-full px-2 py-0.5" style="background: var(--bg-elev-1)">
                {{ work.price > 0 ? `JP¥${work.price}` : "免费" }}
              </span>
              <span v-if="work.ageCategory" class="rounded-full px-2 py-0.5" style="background: var(--bg-elev-1)">
                {{ work.ageCategory }}
              </span>
              <span v-if="work.releaseDate" class="rounded-full px-2 py-0.5" style="background: var(--bg-elev-1)">
                {{ work.releaseDate }}
              </span>
            </div>

            <div v-if="work.rank?.length" class="mt-2 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span style="color: var(--text-3)">榜单</span>
              <span
                v-for="r in work.rank"
                :key="`${r.term}-${r.category}-${r.rankDate}`"
                class="rounded-full px-2 py-0.5"
                style="background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)"
              >
                {{ rankLabel(r) }} 第 {{ r.rank }} 名
              </span>
            </div>

            <div v-if="editionOptions.length > 1" class="mt-3 flex flex-wrap items-center gap-1.5 text-[11.5px]">
              <span style="color: var(--text-3)">语言版本</span>
              <button
                v-for="ed in editionOptions"
                :key="ed.workNo"
                type="button"
                class="rounded-full px-2 py-0.5 transition-colors"
                :style="
                  ed.workNo === work.workNo
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="switchEdition(ed)"
              >
                {{ ed.label || langLabel(ed.lang) }}
              </button>
            </div>

            <div class="mt-4 flex items-center gap-2">
              <button
                type="button"
                class="flex items-center gap-1.5 rounded-full px-4 py-1.5 text-[13px]"
                style="background: var(--grad); color: #fff"
                @click="playAll"
              >
                <Play :size="14" fill="currentColor" />
                播放全部
              </button>
              <button
                type="button"
                class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[13px] transition-colors disabled:opacity-60"
                :style="
                  favorite
                    ? 'background: rgba(146,119,232,0.14); border: 1px solid rgba(146,119,232,0.45); color: var(--theme-1)'
                    : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
                "
                :disabled="favoriteBusy"
                :aria-pressed="favorite"
                @click="toggleFavorite"
              >
                <Heart :size="14" :fill="favorite ? 'currentColor' : undefined" />
                {{ favorite ? "已收藏" : "收藏" }}
              </button>
              <button
                type="button"
                class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[13px] transition-colors"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
                @click="addWholeWorkToQueue"
              >
                <ListPlus :size="14" /> 加入队列
              </button>
              <div class="relative">
                <button
                  type="button"
                  class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[13px] transition-colors disabled:opacity-60"
                  :style="
                    work.progress
                      ? 'background: rgba(146,119,232,0.14); border: 1px solid rgba(146,119,232,0.45); color: var(--theme-1)'
                      : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
                  "
                  :disabled="progressBusy"
                  aria-haspopup="menu"
                  :aria-expanded="progressOpen"
                  @click.stop="toggleProgress"
                >
                  <Bookmark :size="14" />
                  {{ work.progress ? work.progressLabel || "已标记" : "标记进度" }}
                  <ChevronDown :size="12" />
                </button>
                <div
                  v-if="progressOpen"
                  class="absolute left-0 top-[calc(100%+6px)] z-30 w-[136px] overflow-hidden rounded-[9px] py-1 shadow-lg"
                  style="background: var(--bg-elev-2); border: 1px solid var(--stroke)"
                  role="menu"
                >
                  <button
                    v-for="opt in progressOptions"
                    :key="opt.value"
                    type="button"
                    class="flex w-full items-center justify-between px-3 py-1.5 text-left text-[12px] transition-colors hover:opacity-80"
                    style="color: var(--text-2)"
                    role="menuitem"
                    @click.stop="markProgress(opt.value)"
                  >
                    <span>{{ opt.label }}</span>
                    <Check v-if="work.progress === opt.value" :size="12" style="color: var(--theme-1)" />
                  </button>
                  <button
                    v-if="work.progress"
                    type="button"
                    class="flex w-full items-center px-3 py-1.5 text-left text-[12px] transition-colors hover:opacity-80"
                    style="color: var(--text-3); border-top: 1px solid var(--stroke)"
                    role="menuitem"
                    @click.stop="clearProgress()"
                  >
                    删除标记
                  </button>
                </div>
              </div>
              <button
                type="button"
                class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[13px] transition-colors"
                :style="
                  work.myRating > 0 || work.reviewText
                    ? 'background: rgba(146,119,232,0.14); border: 1px solid rgba(146,119,232,0.45); color: var(--theme-1)'
                    : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)'
                "
                @click="openReview"
              >
                <Star :size="14" :fill="work.myRating > 0 ? 'currentColor' : undefined" />
                写评论
              </button>
              <button
                type="button"
                class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[13px]"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
                @click="playlistOpen = true"
              >
                <FolderPlus :size="14" /> 加入列表
              </button>
              <button
                v-if="hasDownloadable"
                type="button"
                class="flex items-center gap-1.5 rounded-full px-3 py-1.5 text-[13px]"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
                @click="requestDownload()"
              >
                <Download :size="14" /> 下载
              </button>
              <div class="relative">
                <button
                  type="button"
                  class="flex h-[30px] w-[30px] items-center justify-center rounded-full"
                  style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
                  aria-label="更多操作"
                  aria-haspopup="menu"
                  :aria-expanded="moreOpen"
                  @click.stop="toggleMore"
                >
                  <MoreHorizontal :size="14" />
                </button>
                <div
                  v-if="moreOpen"
                  class="absolute left-0 top-[36px] z-30 w-[176px] overflow-hidden rounded-[10px] py-1 text-[12.5px]"
                  style="background: var(--bg-elev-2); border: 1px solid var(--stroke); box-shadow: 0 12px 32px rgba(0,0,0,0.45)"
                  role="menu"
                  @click.stop
                >
                  <button type="button" class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]" style="color: var(--text-1)" role="menuitem" @click="copyWorkNo">
                    <Copy :size="13" style="color: var(--text-3)" /> 复制 RJ 号
                  </button>
                  <button type="button" class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]" style="color: var(--text-1)" role="menuitem" @click="openInBrowser">
                    <ExternalLink :size="13" style="color: var(--text-3)" /> 浏览器打开
                  </button>
                  <button type="button" class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]" style="color: var(--text-1)" role="menuitem" @click="openReview">
                    <Star :size="13" style="color: var(--text-3)" /> 写评论
                  </button>
                  <button type="button" class="flex w-full items-center gap-2 px-3 py-2 text-left hover:bg-[var(--bg-elev-1)]" style="color: var(--text-1)" role="menuitem" @click="sendFeedback">
                    <Flag :size="13" style="color: var(--text-3)" /> 反馈问题
                  </button>
                </div>
              </div>
            </div>

            <p v-if="editionNotice" class="mt-2 text-[11.5px]" style="color: var(--theme-1)">
              {{ editionNotice }}
            </p>
            <p v-if="favoriteError" class="mt-2 text-[11.5px]" style="color: var(--err)">
              收藏失败：{{ favoriteError }}
            </p>
            <p v-if="playlistNotice" class="mt-2 text-[11.5px]" style="color: var(--theme-1)">
              {{ playlistNotice }}
            </p>
            <p v-if="downloadNotice" class="mt-2 text-[11.5px]" style="color: var(--text-3)">
              {{ downloadNotice }}
            </p>
            <p v-if="feedbackNotice" class="mt-2 text-[11.5px]" style="color: var(--theme-1)">
              {{ feedbackNotice }}
            </p>
            <p v-if="queueNotice" class="mt-2 text-[11.5px]" style="color: var(--theme-1)">
              {{ queueNotice }}
            </p>
            <p v-if="progressNotice" class="mt-2 text-[11.5px]" style="color: var(--theme-1)">
              {{ progressNotice }}
            </p>

            <div v-if="work.tagRefs?.length" class="mt-3 flex flex-wrap gap-1.5">
              <button
                v-for="tag in (work.tagRefs ?? []).slice(0, 12)"
                :key="tag.id"
                type="button"
                class="rounded-full px-2 py-0.5 text-[11px] transition-colors"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-3)"
                @click="openTaxonomy('tag', tag.id, tag.name)"
              >
                {{ tag.name }}
              </button>
            </div>
          </div>
        </div>

        <div class="mt-6 flex items-center gap-1">
          <button
            v-for="tab in [
              { key: 'tracks', label: '曲目' },
              { key: 'subtitles', label: `字幕${subtitleTracks.length ? ' · ' + subtitleTracks.length : ''}` },
              { key: 'meta', label: '信息' },
            ]"
            :key="tab.key"
            type="button"
            class="rounded-full px-3 py-1.5 text-[12.5px]"
            :style="
              activeTab === tab.key
                ? 'background: rgba(146,119,232,0.12); color: var(--theme-1)'
                : 'color: var(--text-3)'
            "
            @click="activeTab = tab.key as typeof activeTab"
          >
            {{ tab.label }}
          </button>
        </div>

        <div v-if="activeTab === 'tracks'" class="mt-2 flex flex-col">
          <TrackRow
            v-for="(track, i) in tracks"
            :key="track.id"
            :track="track"
            :index="i"
            :active="activeIndex === i"
            :selected="selectedTrack === i"
            :playing="playerStore.state.Playing"
            @play="playTrack"
            @queue="queueTrack"
            @next="insertNextTrack"
            @select="selectTrack"
            @subtitle="showTrackSubtitle"
            @download="downloadTrack"
          />
          <p v-if="!tracks.length" class="py-6 text-center text-[12.5px]" style="color: var(--text-3)">
            该作品暂无曲目信息
          </p>
        </div>

        <div v-else-if="activeTab === 'subtitles'" class="mt-3 flex flex-col gap-3">
          <div
            class="flex flex-col gap-2 rounded-[10px] px-4 py-3"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
          >
            <div class="flex items-center justify-between">
              <div class="flex items-center gap-2 text-[12.5px]" style="color: var(--text-2)">
                <Waves :size="14" style="color: var(--theme-1)" />
                <span>音质偏好</span>
              </div>
              <div class="flex items-center gap-1">
                <button
                  type="button"
                  class="rounded-full px-2.5 py-1 text-[11.5px]"
                  :style="
                    !preferLossless
                      ? 'background: rgba(146,119,232,0.12); color: var(--theme-1)'
                      : 'color: var(--text-3)'
                  "
                  @click="preferLossless = false"
                >
                  压缩
                </button>
                <button
                  type="button"
                  class="rounded-full px-2.5 py-1 text-[11.5px] disabled:opacity-50"
                  :disabled="!losslessCount"
                  :style="
                    preferLossless
                      ? 'background: rgba(146,119,232,0.12); color: var(--theme-1)'
                      : 'color: var(--text-3)'
                  "
                  @click="preferLossless = true"
                >
                  原声
                </button>
              </div>
            </div>
            <p class="text-[11.5px]" style="color: var(--text-3)">
              {{
                losslessCount
                  ? `本作品含 ${losslessCount} 条原声轨道，播放时将按偏好自动选择音质。`
                  : "本作品未提供原声轨道，将使用压缩音质播放。"
              }}
            </p>
            <p v-if="qualityNotice" class="text-[11.5px]" style="color: var(--text-2)">{{ qualityNotice }}</p>
          </div>

          <div
            v-for="track in subtitleTracks"
            :key="track.id"
            class="flex items-center gap-3 rounded-[10px] px-4 py-2.5"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
          >
            <Subtitles :size="14" style="color: var(--theme-1)" />
            <div class="min-w-0 flex-1">
              <p class="truncate text-[12.5px]" style="color: var(--text-1)">{{ track.title }}</p>
              <p class="mt-0.5 text-[11px]" style="color: var(--text-3)">
                轨道 {{ track.index + 1 }} · {{ subtitleFormat(track.subtitleUrl).toUpperCase() }} 字幕
              </p>
            </div>
            <button
              type="button"
              class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[11.5px]"
              style="background: var(--bg-elev-2); color: var(--text-2)"
              @click="playTrack(track.index)"
            >
              <Radio :size="11" /> 播放该轨
            </button>
          </div>

          <p v-if="!subtitleTracks.length" class="py-6 text-center text-[12.5px]" style="color: var(--text-3)">
            该作品暂无可用字幕文件
          </p>
        </div>

        <div v-else class="mt-3 flex flex-col gap-2 text-[13px]" style="color: var(--text-2)">
          <p v-if="work.releaseDate">发售日期：{{ work.releaseDate }}</p>
          <p v-if="work.circle">社团：{{ work.circle }}</p>
          <p v-if="work.vas.length">声优：{{ work.vas.join(" / ") }}</p>
          <p v-if="work.tags.length">标签：{{ work.tags.join(" / ") }}</p>
          <p>轨道数：{{ tracks.length }} · 总时长：{{ formatDuration(totalDuration) }}</p>
          <p v-if="work.rating">评分：★ {{ work.rating.toFixed(1) }}（{{ work.rateCount }} 人评价）</p>
          <p v-if="work.dlCount">销量：{{ work.dlCount }}</p>
          <p v-if="work.reviewCount">评论数：{{ work.reviewCount }}</p>
          <p>价格：{{ work.price > 0 ? `JP¥${work.price}` : "免费" }}</p>
          <p v-if="work.ageCategory">年龄分级：{{ work.ageCategory }}</p>
          <p v-if="work.sourceType">来源：{{ work.sourceType }}</p>
          <p v-if="work.rank?.length">
            榜单：
            <span v-for="(r, i) in work.rank" :key="i">
              {{ rankLabel(r) }} 第 {{ r.rank }} 名{{ i < work.rank.length - 1 ? "，" : "" }}
            </span>
          </p>
        </div>
      </template>
      <section
        v-if="neighborsLoading || neighbors.length"
        class="mt-8"
        style="border-top: 1px solid var(--stroke)"
      >
        <div class="flex items-center gap-2 pt-5">
          <h2 class="text-[14px] font-semibold" style="color: var(--text-1)">相似作品</h2>
          <span class="text-[11.5px]" style="color: var(--text-3)">基于本站推荐</span>
        </div>
        <div v-if="neighborsLoading" class="mt-3 text-[12px]" style="color: var(--text-3)">
          加载中…
        </div>
        <div v-else class="mt-3 grid gap-x-3" style="grid-template-columns: repeat(auto-fill, minmax(132px, 1fr)); row-gap: 14px">
          <button
            v-for="item in neighbors"
            :key="item.id"
            type="button"
            class="group text-left"
            @click="router.push({ path: `/work/${item.workNo}` })"
          >
            <div
              class="relative aspect-square w-full overflow-hidden rounded-[10px]"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
            >
              <img
                v-if="item.coverUrl"
                :src="item.coverUrl"
                :alt="item.title"
                loading="lazy"
                decoding="async"
                class="h-full w-full object-cover transition-transform duration-200 group-hover:scale-[1.03]"
              />
              <div v-else class="flex h-full w-full items-center justify-center text-[12px]" style="color: var(--text-3)">
                无封面
              </div>
            </div>
            <p class="mt-1.5 line-clamp-2 text-[12px]" style="color: var(--text-2)">{{ item.title }}</p>
          </button>
        </div>
        <p v-if="!neighborsLoading && !neighbors.length" class="mt-3 text-[12px]" style="color: var(--text-3)">
          暂无相似作品（该能力需要站点账号的收听行为数据）
        </p>
      </section>
    </template>

    <div
      v-if="reviewOpen"
      class="fixed inset-0 z-50 flex items-center justify-center p-6"
      style="background: rgba(0,0,0,0.55)"
      @click.self="closeReview"
    >
      <div
        class="w-full max-w-[440px] overflow-hidden rounded-[14px]"
        style="background: var(--bg-elev-2); border: 1px solid var(--stroke); box-shadow: 0 24px 64px rgba(0,0,0,0.5)"
      >
        <div class="flex items-center justify-between px-5 py-3.5" style="border-bottom: 1px solid var(--stroke)">
          <h2 class="text-[14.5px] font-semibold" style="color: var(--text-1)">我的评论</h2>
          <button
            type="button"
            class="flex h-[26px] w-[26px] items-center justify-center rounded-full"
            style="background: var(--bg-elev-1); color: var(--text-3)"
            aria-label="关闭"
            @click="closeReview"
          >
            <X :size="14" />
          </button>
        </div>

        <div class="px-5 py-4">
          <div class="flex items-center gap-1.5">
            <button
              v-for="n in 5"
              :key="n"
              type="button"
              class="transition-transform hover:scale-110"
              :aria-label="`${n} 星`"
              @click="setReviewRating(n)"
            >
              <Star
                :size="24"
                :fill="n <= reviewRating ? 'currentColor' : 'none'"
                :style="n <= reviewRating ? 'color: #f5b301' : 'color: var(--text-3)'"
              />
            </button>
            <span class="ml-1.5 text-[12px]" style="color: var(--text-3)">
              {{ reviewRating > 0 ? `${reviewRating} 星` : "未打分" }}
            </span>
          </div>

          <div class="mt-3.5 flex flex-wrap items-center gap-1.5">
            <span class="text-[11.5px]" style="color: var(--text-3)">进度</span>
            <button
              v-for="opt in progressOptions"
              :key="opt.value"
              type="button"
              class="rounded-full px-2.5 py-1 text-[11.5px] transition-colors"
              :style="
                reviewProgress === opt.value
                  ? 'background: rgba(146,119,232,0.14); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.45)'
                  : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
              "
              @click="reviewProgress = reviewProgress === opt.value ? '' : opt.value"
            >
              {{ opt.label }}
            </button>
          </div>

          <textarea
            v-model="reviewText"
            rows="4"
            maxlength="1000"
            placeholder="写下你对这部作品的感受…"
            class="mt-3.5 w-full resize-none rounded-[10px] px-3 py-2.5 text-[12.5px] outline-none"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-1)"
          />

          <p v-if="reviewNotice" class="mt-2 text-[11.5px]" style="color: var(--theme-1)">{{ reviewNotice }}</p>
        </div>

        <div class="flex items-center gap-2 px-5 py-3.5" style="border-top: 1px solid var(--stroke)">
          <button
            v-if="work && (work.myRating > 0 || work.reviewText || work.progress)"
            type="button"
            class="rounded-full px-3 py-1.5 text-[12.5px] disabled:opacity-50"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-3)"
            :disabled="reviewBusy"
            @click="deleteReview"
          >
            删除标记
          </button>
          <div class="ml-auto flex items-center gap-2">
            <button
              type="button"
              class="rounded-full px-3.5 py-1.5 text-[12.5px]"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
              @click="closeReview"
            >
              取消
            </button>
            <button
              type="button"
              class="rounded-full px-4 py-1.5 text-[12.5px] disabled:opacity-60"
              style="background: var(--grad); color: #fff"
              :disabled="reviewBusy"
              @click="saveReview"
            >
              {{ reviewBusy ? "保存中…" : "确定" }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <PlaylistDialog
      :open="playlistOpen"
      :works="numericId ? [numericId] : []"
      @close="playlistOpen = false"
      @saved="onPlaylistSaved()"
    />
  </div>
</template>