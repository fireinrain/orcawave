<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { Heart, ListMusic, History, Play, Lock, Users, Globe, SkipForward, Plus, Dices } from "@lucide/vue";
import WorkGrid from "../components/ui/WorkGrid.vue";
import ErrorState from "../components/ui/ErrorState.vue";
import { viewMode } from "../lib/viewMode";
import PlaylistDialog from "../components/ui/PlaylistDialog.vue";
import { library, player } from "../lib/api";
import { useSettingsStore } from "../stores/settings";
import { formatDuration, formatRelativeTime } from "../lib/format";
import type { HistoryEntry, Playlist, Work } from "../lib/types";
import { userMessage, navigateErrorTarget, errorAction } from "../lib/errors";
import { offline } from "../lib/network";

const router = useRouter();
const settingsStore = useSettingsStore();

const historyEnabled = computed(() => settingsStore.value.historyEnabled !== false);

async function toggleHistory() {
  await settingsStore.update({ historyEnabled: !historyEnabled.value });
  await load();
}

const favorites = ref<Work[]>([]);
const favoriteTotal = ref(0);
const playlists = ref<Playlist[]>([]);
const history = ref<HistoryEntry[]>([]);
const loading = ref(true);
const error = ref("");
const playlistDialogOpen = ref(false);
const randomBusy = ref(false);
const randomNotice = ref("");

const privacyMeta = [
  { label: "私密", icon: Lock },
  { label: "不公开", icon: Users },
  { label: "公开", icon: Globe },
];

const userPlaylists = computed(() => playlists.value.filter((p) => !p.isSystem));

function playlistLabel(p: Playlist) {
  if (p.name === "__SYS_PLAYLIST_MARKED") return "我标记的";
  if (p.name === "__SYS_PLAYLIST_LIKED") return "我喜欢的";
  return p.name;
}

async function load() {
  loading.value = true;
  await settingsStore.load();
  error.value = "";
  try {
    const [fav, pl, his] = await Promise.all([
      library.favorites(settingsStore.value.baseUrl, 1, 5),
      library.playlists(settingsStore.value.baseUrl, "all", 1, 100),
      historyEnabled.value ? player.listHistory(5) : Promise.resolve([]),
    ]);
    favorites.value = fav.works;
    favoriteTotal.value = fav.totalCount;
    playlists.value = pl[0];
    history.value = his;
  } catch (err) {
    error.value = userMessage(err);
  } finally {
    loading.value = false;
  }
}

async function playWork(work: Work) {
  await player.playWork(settingsStore.value.baseUrl, work.numericId);
}

function openWork(work: Work) {
  router.push({ path: `/work/${work.workNo}` });
}

async function randomFrom(source: "favorites" | "history") {
  if (randomBusy.value) return;
  randomBusy.value = true;
  randomNotice.value = "";
  try {
    if (source === "favorites") {
      if (!favorites.value.length) {
        randomNotice.value = "还没有收藏，先去发现页挑几部。";
        return;
      }
      const pick = favorites.value[Math.floor(Math.random() * favorites.value.length)];
      await playWork(pick);
      return;
    }
    if (!history.value.length) {
      randomNotice.value = "还没有播放记录，先播放任意作品。";
      return;
    }
    const pick = history.value[Math.floor(Math.random() * history.value.length)];
    await resume(pick);
  } catch (err) {
    randomNotice.value = userMessage(err);
  } finally {
    randomBusy.value = false;
  }
}

async function resume(entry: HistoryEntry) {
  await player.playWork(settingsStore.value.baseUrl, entry.NumericID);
}

async function resumeLast() {
  const latest = history.value[0];
  if (latest) await resume(latest);
}

function openPlaylist(p: Playlist) {
  if (p.name === "__SYS_PLAYLIST_MARKED") {
    router.push("/favorites");
    return;
  }
  router.push({
    path: `/library/playlists/${p.id}`,
    query: { name: p.isSystem ? playlistLabel(p) : p.name },
  });
}

onMounted(load);
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <h1 class="text-[21px] font-semibold" style="color: var(--text-1)">我的</h1>
    <p class="mt-0.5 text-[12.5px]" style="color: var(--text-3)">
      收藏与播放列表来自站点账号；播放历史仅保存在本地。
    </p>
    <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
      收藏是站点系统歌单（与详情页「收藏」联动），进度与评价是独立的标记记录，可在
      <RouterLink to="/favorites" style="color: var(--theme-1)">我的收藏</RouterLink>
      的两个 Tab 分别查看。
    </p>

    <ErrorState
      v-if="error && !offline"
      class="mt-4"
      :message="error"
      :action-label="errorAction(error)?.label ?? ''"
      @retry="load"
      @action="navigateErrorTarget(router, error)"
    />

    <section class="mt-5">
      <div class="flex items-center justify-between">
        <h2 class="flex items-center gap-2 text-[15px] font-semibold" style="color: var(--text-1)">
          <Heart :size="15" style="color: var(--theme-1)" /> 收藏作品
          <span v-if="favoriteTotal" class="text-[12px] tabular-nums" style="color: var(--text-3)">
            {{ favoriteTotal }}
          </span>
        </h2>
        <div class="flex items-center gap-3">
          <button
            type="button"
            class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[11.5px] disabled:opacity-50"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
            :disabled="randomBusy"
            @click="randomFrom('favorites')"
          >
            <Dices :size="11" /> 随机一部
          </button>
          <RouterLink to="/favorites" class="text-[12px]" style="color: var(--theme-1)">
            查看全部 →
          </RouterLink>
        </div>
      </div>
      <p v-if="randomNotice" class="mt-1.5 text-[11.5px]" style="color: var(--warn)">{{ randomNotice }}</p>

      <div v-if="!loading && !favorites.length" class="mt-2 flex flex-wrap items-center gap-2">
        <p class="text-[12px]" style="color: var(--text-3)">
          {{ offline ? "当前离线，且没有缓存的收藏；已下载的作品可在「下载」页离线播放。" : "还没有收藏，去发现页逛逛。" }}
        </p>
        <button
          type="button"
          class="rounded-full px-3 py-1 text-[12px]"
          style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
          @click="router.push(offline ? '/downloads' : '/discover')"
        >
          {{ offline ? "查看已下载内容" : "去发现作品" }}
        </button>
      </div>
      <WorkGrid
        v-else
        class="mt-3"
        :mode="viewMode"
        :works="favorites"
        :loading="loading"
        :skeleton-count="5"
        @play="playWork"
        @open="openWork"
      />
    </section>

    <section class="mt-7">
      <div class="flex items-center justify-between">
        <h2 class="flex items-center gap-2 text-[15px] font-semibold" style="color: var(--text-1)">
          <ListMusic :size="15" style="color: var(--ok)" /> 播放列表
          <span v-if="playlists.length" class="text-[12px] tabular-nums" style="color: var(--text-3)">
            {{ playlists.length }}
          </span>
        </h2>
        <div class="flex items-center gap-3">
          <button
            type="button"
            class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[11.5px]"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
            @click="playlistDialogOpen = true"
          >
            <Plus :size="11" /> 新建
          </button>
          <RouterLink to="/library/playlists" class="text-[12px]" style="color: var(--theme-1)">
            查看全部 →
          </RouterLink>
        </div>
      </div>

      <div v-if="!loading && !playlists.length" class="mt-2 flex flex-wrap items-center gap-2">
        <p class="text-[12px]" style="color: var(--text-3)">
          站点账号下还没有播放列表，点右上角「新建」创建一个。
        </p>
        <button
          type="button"
          class="rounded-full px-3 py-1 text-[12px]"
          style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
          @click="playlistDialogOpen = true"
        >
          新建列表
        </button>
      </div>
      <div v-else class="mt-3 grid gap-2" style="grid-template-columns: repeat(auto-fill, minmax(220px, 1fr))">
        <button
          v-for="p in playlists.slice(0, 5)"
          :key="p.id"
          type="button"
          class="flex items-center gap-2.5 rounded-[10px] p-2.5 text-left transition-colors"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
          @click="openPlaylist(p)"
        >
          <div class="h-10 w-10 shrink-0 overflow-hidden rounded-[7px]" style="background: var(--bg-elev-2)">
            <img
              v-if="p.mainCoverUrl"
              :src="p.mainCoverUrl"
              alt=""
              loading="lazy"
              decoding="async"
              class="h-full w-full object-cover"
            />
          </div>
          <div class="min-w-0 flex-1">
            <p class="truncate text-[12.5px]" style="color: var(--text-1)">{{ playlistLabel(p) }}</p>
            <p class="mt-0.5 flex items-center gap-1 text-[11px]" style="color: var(--text-3)">
              <component :is="privacyMeta[p.privacy]?.icon || Lock" :size="10" />
              {{ privacyMeta[p.privacy]?.label || "私密" }} · {{ p.worksCount }} 部
            </p>
          </div>
        </button>
      </div>
      <p v-if="userPlaylists.length === 0 && playlists.length" class="mt-2 text-[11.5px]" style="color: var(--text-3)">
        还没有自建播放列表，点右上角「新建」开始整理。
      </p>
    </section>

    <section class="mt-7">
      <div class="flex items-center justify-between">
        <h2 class="flex items-center gap-2 text-[15px] font-semibold" style="color: var(--text-1)">
          <History :size="15" style="color: var(--theme-2)" /> 历史
        </h2>
        <div class="flex items-center gap-3">
          <button
            v-if="history.length && historyEnabled"
            type="button"
            class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[11.5px]"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
            @click="resumeLast"
          >
            <SkipForward :size="11" /> 继续上次播放
          </button>
          <button
            v-if="history.length && historyEnabled"
            type="button"
            class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[11.5px] disabled:opacity-50"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
            :disabled="randomBusy"
            @click="randomFrom('history')"
          >
            <Dices :size="11" /> 随机重温
          </button>
          <button
            type="button"
            class="text-[11.5px] underline-offset-2 hover:underline"
            style="color: var(--text-3)"
            @click="toggleHistory"
          >
            {{ historyEnabled ? "关闭历史记录" : "开启历史记录" }}
          </button>
          <RouterLink to="/history" class="text-[12px]" style="color: var(--theme-1)">
            查看全部 →
          </RouterLink>
        </div>
      </div>

      <p v-if="!historyEnabled" class="mt-2 text-[12px]" style="color: var(--text-3)">
        历史记录已关闭；重新开启后才会记录新的播放进度。
      </p>
      <div v-else-if="!loading && !history.length" class="mt-2 flex flex-wrap items-center gap-2">
        <p class="text-[12px]" style="color: var(--text-3)">还没有播放记录，播放任意作品后这里会记录进度。</p>
        <button
          type="button"
          class="rounded-full px-3 py-1 text-[12px]"
          style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
          @click="router.push('/discover')"
        >
          去发现作品
        </button>
      </div>
      <div v-else-if="historyEnabled" class="mt-3 flex flex-col gap-1.5">
        <div
          v-for="entry in history"
          :key="entry.ID"
          class="flex items-center gap-2.5 rounded-[10px] px-3 py-2"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
        >
          <button
            type="button"
            class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full"
            style="background: var(--bg-elev-2); color: var(--text-2)"
            aria-label="继续播放"
            @click="resume(entry)"
          >
            <Play :size="12" fill="currentColor" />
          </button>
          <button type="button" class="min-w-0 flex-1 text-left" @click="router.push(`/work/${entry.WorkID}`)">
            <p class="truncate text-[12.5px]" style="color: var(--text-1)">{{ entry.Title }}</p>
            <p class="mt-0.5 truncate text-[11px]" style="color: var(--text-3)">
              {{ entry.WorkID }} · 第 {{ entry.TrackIndex + 1 }} 轨
              <span v-if="entry.PositionMS > 0"> · {{ formatDuration(entry.PositionMS / 1000) }}</span>
            </p>
          </button>
          <span class="shrink-0 text-[11px]" style="color: var(--text-3)">
            {{ formatRelativeTime(entry.PlayedAt) }}
          </span>
        </div>
      </div>
    </section>

    <PlaylistDialog
      :open="playlistDialogOpen"
      @close="playlistDialogOpen = false"
      @saved="load()"
    />
  </div>
</template>