<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ListMusic, ArrowLeft, Settings2, Dices } from "@lucide/vue";
import WorkGrid from "../components/ui/WorkGrid.vue";
import { viewMode } from "../lib/viewMode";
import EmptyState from "../components/ui/EmptyState.vue";
import ErrorState from "../components/ui/ErrorState.vue";
import PlaylistDialog from "../components/ui/PlaylistDialog.vue";
import { library, player } from "../lib/api";
import { useSettingsStore } from "../stores/settings";
import type { Playlist, Work } from "../lib/types";
import { userMessage, navigateErrorTarget, errorAction } from "../lib/errors";
import { offline, offlineEmpty } from "../lib/network";

const route = useRoute();
const router = useRouter();
const settingsStore = useSettingsStore();

const works = ref<Work[]>([]);
const loading = ref(true);
const error = ref("");
const page = ref(1);
const hasMore = ref(false);
const total = ref(0);
const loadingMore = ref(false);

const meta = ref<Playlist | null>(null);
const dialogOpen = ref(false);
const removing = ref(false);
const notice = ref("");
const sortedHint = ref("");
const randomNotice = ref("");
const customOrder = ref(false);

const playlistId = computed(() => String(route.params.id ?? ""));
function systemLabel(name: string) {
  if (name === "__SYS_PLAYLIST_MARKED") return "我标记的";
  if (name === "__SYS_PLAYLIST_LIKED") return "我喜欢的";
  return name;
}

const title = computed(() => {
  const current = meta.value;
  if (current) return current.isSystem ? systemLabel(current.name) : current.name;
  const name = route.query.name;
  if (typeof name === "string" && name) return isSystemPlaylist.value ? systemLabel(name) : name;
  return "播放列表";
});
const isSystemPlaylist = computed(() => {
  if (meta.value) return meta.value.isSystem;
  const raw = String(route.params.id ?? "");
  const name = typeof route.query.name === "string" ? route.query.name : "";
  return raw.startsWith("__SYS_PLAYLIST_") || name.startsWith("__SYS_PLAYLIST_");
});

const editable = computed(() => !isSystemPlaylist.value);

function orderKey() {
  return `orcawave.playlistOrder.${playlistId.value}`;
}

function readOrder(): string[] {
  if (!playlistId.value) return [];
  try {
    const raw = window.localStorage.getItem(orderKey());
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((item) => typeof item === "string") : [];
  } catch {
    return [];
  }
}

function dropFromOrder(removedId: string) {
  const order = readOrder();
  if (!order.length) return;
  const next = order.filter((id) => id !== removedId);
  try {
    if (next.length) window.localStorage.setItem(orderKey(), JSON.stringify(next));
    else window.localStorage.removeItem(orderKey());
  } catch {
    // 存储不可用时忽略
  }
  customOrder.value = next.length > 0;
}

function writeOrder(ids: string[]) {
  if (!playlistId.value) return;
  try {
    window.localStorage.setItem(orderKey(), JSON.stringify(ids));
    customOrder.value = ids.length > 0;
  } catch {
    notice.value = "本地排序未能保存";
  }
}

function resetOrder() {
  if (!playlistId.value) return;
  try {
    window.localStorage.removeItem(orderKey());
  } catch {
    // 存储不可用时忽略
  }
  customOrder.value = false;
  sortedHint.value = "";
  void load();
}

function applyOrder(list: Work[]): Work[] {
  const order = readOrder();
  if (!order.length) return list;
  const rank = new Map(order.map((id, index) => [id, index]));
  const known = list.filter((w) => rank.has(w.id)).sort((a, b) => (rank.get(a.id) ?? 0) - (rank.get(b.id) ?? 0));
  const unknown = list.filter((w) => !rank.has(w.id));
  return [...known, ...unknown];
}

function reorder(from: number, to: number) {
  if (from === to) return;
  const list = [...works.value];
  const [moved] = list.splice(from, 1);
  if (!moved) return;
  list.splice(to, 0, moved);
  works.value = list;
  writeOrder(list.map((w) => w.id));
  sortedHint.value = hasMore.value
    ? `顺序已更新，仅对已加载的 ${list.length} 部生效并保存在本机`
    : "顺序已更新，仅保存在本机";
  window.setTimeout(() => (sortedHint.value = ""), 3000);
}

async function loadMeta() {
  if (!playlistId.value) return;
  try {
    const [list] = await library.playlists(settingsStore.value.baseUrl, "all", 1, 100);
    meta.value = list.find((p) => p.id === playlistId.value) ?? null;
  } catch {
    meta.value = null;
  }
}

async function load(reset = true) {
  if (reset) {
    page.value = 1;
    loading.value = true;
    error.value = "";
  }
  try {
    const result = await library.playlistWorks(settingsStore.value.baseUrl, playlistId.value, page.value, 24);
    works.value = reset ? applyOrder(result.works) : applyOrder([...works.value, ...result.works]);
    if (reset) customOrder.value = readOrder().length > 0;
    hasMore.value = result.hasMore;
    total.value = result.totalCount;
  } catch (err) {
    error.value = userMessage(err);
  } finally {
    loading.value = false;
    loadingMore.value = false;
  }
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

async function playRandom() {
  if (!works.value.length) {
    randomNotice.value = "当前列表没有可播放的作品。";
    window.setTimeout(() => (randomNotice.value = ""), 2400);
    return;
  }
  const pick = works.value[Math.floor(Math.random() * works.value.length)];
  randomNotice.value = `随机播放：${pick.title}`;
  window.setTimeout(() => (randomNotice.value = ""), 2400);
  await player.playWork(settingsStore.value.baseUrl, pick.numericId);
}

function openWork(work: Work) {
  router.push({ path: `/work/${work.workNo}` });
}

async function removeWork(work: Work) {
  if (removing.value || !editable.value) return;
  removing.value = true;
  notice.value = "";
  try {
    await library.removeWorksFromPlaylist(settingsStore.value.baseUrl, playlistId.value, [work.numericId]);
    works.value = works.value.filter((item) => item.id !== work.id);
    total.value = Math.max(0, total.value - 1);
    if (meta.value) meta.value = { ...meta.value, worksCount: Math.max(0, meta.value.worksCount - 1) };
    dropFromOrder(work.id);
    notice.value = "已移出该作品";
    window.setTimeout(() => (notice.value = ""), 2400);
  } catch (err) {
    notice.value = userMessage(err);
  } finally {
    removing.value = false;
  }
}

async function onSaved() {
  await loadMeta();
  if (!meta.value) {
    router.push("/library/playlists");
    return;
  }
  await load();
}

onMounted(() => {
  void loadMeta();
  void load();
});
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <div class="flex items-center gap-2">
      <button
        type="button"
        class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[12px]"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
        @click="router.push('/library/playlists')"
      >
        <ArrowLeft :size="13" /> 返回
      </button>
      <ListMusic :size="18" style="color: var(--ok)" />
      <h1 class="min-w-0 truncate text-[21px] font-semibold" style="color: var(--text-1)">{{ title }}</h1>
      <span v-if="total" class="shrink-0 text-[12px]" style="color: var(--text-3)">共 {{ total }} 部</span>
      <button
        v-if="editable && customOrder"
        type="button"
        class="shrink-0 rounded-full px-2 py-0.5 text-[11px]"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--theme-2)"
        title="恢复站点默认顺序"
        @click="resetOrder"
      >
        自定义顺序 · 恢复
      </button>
      <span class="flex-1"></span>
      <button
        v-if="works.length"
        type="button"
        class="flex shrink-0 items-center gap-1 rounded-full px-2.5 py-1 text-[12px]"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
        @click="playRandom"
      >
        <Dices :size="13" /> 随机一部
      </button>
      <button
        v-if="editable"
        type="button"
        class="flex shrink-0 items-center gap-1 rounded-full px-2.5 py-1 text-[12px]"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
        @click="dialogOpen = true"
      >
        <Settings2 :size="13" /> 编辑
      </button>
    </div>

    <p v-if="meta?.description" class="mt-1.5 text-[12px]" style="color: var(--text-3)">{{ meta.description }}</p>
    <p v-if="notice" class="mt-1.5 text-[11.5px]" style="color: var(--theme-1)">{{ notice }}</p>
    <p v-if="randomNotice" class="mt-1.5 text-[11.5px]" style="color: var(--theme-2)">{{ randomNotice }}</p>
    <p v-if="sortedHint" class="mt-1.5 text-[11.5px]" style="color: var(--theme-2)">{{ sortedHint }}</p>

    <ErrorState
      v-if="error && !offline"
      class="mt-6"
      :message="error"
      :action-label="errorAction(error)?.label ?? ''"
      @retry="load()"
      @action="navigateErrorTarget(router, error)"
    />

    <template v-else>
      <WorkGrid v-if="loading" class="mt-5"
        :mode="viewMode" :works="[]" loading :skeleton-count="8" />

      <EmptyState
        v-else-if="!works.length"
        class="mt-4"
        :title="offline ? offlineEmpty.title : '歌单里还没有作品'"
        :description="
          offline
            ? offlineEmpty.description
            : editable
              ? '在作品卡片上右键选择「加入播放列表」，或在队列里点「保存为播放列表」。'
              : '系统歌单由站点账号维护，在作品详情页点按收藏即可加入。'
        "
        :action-label="offline ? offlineEmpty.actionLabel : '去发现作品'"
        @action="router.push(offline ? '/downloads' : '/discover')"
      />

      <template v-else>
        <WorkGrid
          class="mt-5"
        :mode="viewMode"
          :works="works"
          :removable="editable"
          :sortable="editable"
          @play="playWork"
          @open="openWork"
          @remove="removeWork"
          @reorder="reorder"
        />
        <div v-if="hasMore" class="mt-6 flex justify-center">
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

    <PlaylistDialog
      :open="dialogOpen"
      :editing="meta"
      @close="dialogOpen = false"
      @saved="onSaved()"
    />
  </div>
</template>