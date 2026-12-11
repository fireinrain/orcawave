<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { ListMusic, Lock, Globe, Users, Plus, Settings2 } from "@lucide/vue";
import EmptyState from "../components/ui/EmptyState.vue";
import ErrorState from "../components/ui/ErrorState.vue";
import PlaylistDialog from "../components/ui/PlaylistDialog.vue";
import { library } from "../lib/api";
import { useSettingsStore } from "../stores/settings";
import type { Playlist } from "../lib/types";
import { userMessage, navigateErrorTarget, errorAction } from "../lib/errors";
import { offline, offlineEmpty } from "../lib/network";

const router = useRouter();
const settingsStore = useSettingsStore();

const playlists = ref<Playlist[]>([]);
const loading = ref(true);
const error = ref("");

const dialogOpen = ref(false);
const editing = ref<Playlist | null>(null);

const userPlaylists = computed(() => playlists.value.filter((p) => !p.isSystem));

const privacyMeta = [
  { label: "私密", icon: Lock },
  { label: "不公开", icon: Users },
  { label: "公开", icon: Globe },
];

function systemLabel(name: string) {
  if (name === "__SYS_PLAYLIST_MARKED") return "我标记的";
  if (name === "__SYS_PLAYLIST_LIKED") return "我喜欢的";
  return name;
}

async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [list] = await library.playlists(settingsStore.value.baseUrl, "all", 1, 100);
    playlists.value = list;
  } catch (err) {
    error.value = userMessage(err);
  } finally {
    loading.value = false;
  }
}

function openPlaylist(p: Playlist) {
  if (p.name === "__SYS_PLAYLIST_MARKED") {
    router.push("/favorites");
    return;
  }
  router.push({
    path: `/library/playlists/${p.id}`,
    query: { name: p.isSystem ? systemLabel(p.name) : p.name },
  });
}

function openCreate() {
  editing.value = null;
  dialogOpen.value = true;
}

function openEdit(p: Playlist) {
  editing.value = p;
  dialogOpen.value = true;
}

onMounted(load);
</script>

<template>
  <div class="px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
    <div class="flex items-start gap-3">
      <div class="min-w-0 flex-1">
        <h1 class="flex items-center gap-2 text-[21px] font-semibold" style="color: var(--text-1)">
          <ListMusic :size="18" style="color: var(--ok)" /> 播放列表
        </h1>
        <p class="mt-0.5 text-[12.5px]" style="color: var(--text-3)">
          系统歌单与自建列表均来自站点账号，可在这里新建、编辑或删除自建列表。
        </p>
      </div>
      <button
        type="button"
        class="flex shrink-0 items-center gap-1 rounded-full px-3 py-1.5 text-[12.5px]"
        style="background: var(--grad); color: #fff"
        @click="openCreate"
      >
        <Plus :size="13" /> 新建列表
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

    <div v-else-if="loading" class="mt-5 grid gap-3" style="grid-template-columns: repeat(auto-fill, minmax(240px, 1fr))">
      <div
        v-for="i in 4"
        :key="i"
        class="h-[92px] animate-pulse rounded-[11px]"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
      />
    </div>

    <template v-else>
      <div v-if="playlists.length" class="mt-5 grid gap-3" style="grid-template-columns: repeat(auto-fill, minmax(240px, 1fr))">
        <div
          v-for="p in playlists"
          :key="p.id"
          class="group relative flex items-center gap-3 rounded-[11px] p-3"
          style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
        >
          <button type="button" class="flex min-w-0 flex-1 items-center gap-3 text-left" @click="openPlaylist(p)">
            <div class="h-14 w-14 shrink-0 overflow-hidden rounded-[9px]" style="background: var(--bg-elev-2)">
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
              <h2 class="truncate text-[14px]" style="color: var(--text-1)">
                {{ p.isSystem ? systemLabel(p.name) : p.name }}
              </h2>
              <p class="mt-1 flex items-center gap-1.5 text-[11.5px]" style="color: var(--text-3)">
                <component :is="privacyMeta[p.privacy]?.icon || Lock" :size="11" />
                {{ privacyMeta[p.privacy]?.label || "私密" }} · {{ p.worksCount }} 部
              </p>
            </div>
          </button>
          <button
            v-if="!p.isSystem"
            type="button"
            class="shrink-0 rounded-full p-1.5 opacity-0 transition-opacity group-hover:opacity-100"
            style="background: var(--bg-elev-2); color: var(--text-2)"
            aria-label="编辑播放列表"
            @click.stop="openEdit(p)"
          >
            <Settings2 :size="13" />
          </button>
        </div>
      </div>

      <EmptyState
        v-else
        class="mt-6"
        :title="offline ? offlineEmpty.title : '暂无播放列表'"
        :description="
          offline
            ? offlineEmpty.description
            : '站点账号下还没有任何播放列表；收藏作品会自动归入系统歌单。'
        "
        :action-label="offline ? offlineEmpty.actionLabel : '新建列表'"
        @action="offline ? router.push('/downloads') : openCreate()"
      />

      <p v-if="userPlaylists.length === 0 && playlists.length" class="mt-4 text-[12px]" style="color: var(--text-3)">
        还没有自建播放列表，点击右上角「新建列表」开始整理。
      </p>
    </template>

    <PlaylistDialog
      :open="dialogOpen"
      :editing="editing"
      @close="dialogOpen = false"
      @saved="load()"
    />
  </div>
</template>