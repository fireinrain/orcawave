<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { X, ListMusic, Plus, Lock, Globe, Users, Trash2 } from "@lucide/vue";
import { library } from "../../lib/api";
import { useSettingsStore } from "../../stores/settings";
import type { Playlist } from "../../lib/types";
import { userMessage } from "../../lib/errors";

const props = defineProps<{ open: boolean; works?: number[]; editing?: Playlist | null }>();
const emit = defineEmits<{ close: []; saved: [] }>();

const settingsStore = useSettingsStore();

const playlists = ref<Playlist[]>([]);
const loading = ref(false);
const error = ref("");
const notice = ref("");
const busy = ref(false);

const name = ref("");
const description = ref("");
const privacy = ref(0);
const showCreate = ref(false);
const confirmDelete = ref(false);

const privacyMeta = [
  { label: "私密", icon: Lock },
  { label: "不公开", icon: Users },
  { label: "公开", icon: Globe },
];

const editing = computed(() => props.editing ?? null);
const workIds = computed(() => props.works ?? []);
const hasWorks = computed(() => workIds.value.length > 0);
const userPlaylists = computed(() => playlists.value.filter((p) => !p.isSystem));
const mode = computed<"edit" | "add" | "create">(() => {
  if (editing.value) return "edit";
  if (hasWorks.value) return "add";
  return "create";
});

const title = computed(() => {
  if (mode.value === "edit") return "编辑播放列表";
  if (mode.value === "add") return `保存 ${workIds.value.length} 部作品`;
  return "新建播放列表";
});

function notifyChanged() {
  window.dispatchEvent(new CustomEvent("orcawave:playlists-changed"));
}

function flash(message: string) {
  notice.value = message;
  window.setTimeout(() => (notice.value = ""), 2400);
}

async function loadPlaylists() {
  loading.value = true;
  error.value = "";
  try {
    const [list] = await library.playlists(settingsStore.value.baseUrl, "all", 1, 100);
    playlists.value = list;
    if (mode.value === "add" && !list.some((item) => !item.isSystem)) {
      showCreate.value = true;
    }
  } catch (err) {
    error.value = userMessage(err);
  } finally {
    loading.value = false;
  }
}

function resetForm() {
  notice.value = "";
  error.value = "";
  confirmDelete.value = false;
  showCreate.value = false;
  busy.value = false;
  name.value = editing.value?.name ?? "";
  description.value = editing.value?.description ?? "";
  privacy.value = editing.value?.privacy ?? 0;
}

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) return;
    resetForm();
    void loadPlaylists();
  },
);

watch(
  () => props.editing?.id,
  () => {
    if (props.open) resetForm();
  },
);

async function addTo(target: Playlist) {
  if (busy.value || !hasWorks.value) return;
  busy.value = true;
  notice.value = "";
  try {
    await library.addWorksToPlaylist(settingsStore.value.baseUrl, target.id, workIds.value);
    notifyChanged();
    emit("saved");
    emit("close");
  } catch (err) {
    flash(userMessage(err));
  } finally {
    busy.value = false;
  }
}

async function submitCreate() {
  const trimmed = name.value.trim();
  if (!trimmed) {
    flash("请输入播放列表名称");
    return;
  }
  busy.value = true;
  notice.value = "";
  try {
    const id = await library.createPlaylist(
      settingsStore.value.baseUrl,
      trimmed,
      description.value.trim(),
      privacy.value,
    );
    if (hasWorks.value && id) {
      await library.addWorksToPlaylist(settingsStore.value.baseUrl, id, workIds.value);
    }
    notifyChanged();
    emit("saved");
    emit("close");
  } catch (err) {
    flash(userMessage(err));
  } finally {
    busy.value = false;
  }
}

async function submitEdit() {
  const target = editing.value;
  if (!target) return;
  const trimmed = name.value.trim();
  if (!trimmed) {
    flash("请输入播放列表名称");
    return;
  }
  busy.value = true;
  notice.value = "";
  try {
    await library.editPlaylist(
      settingsStore.value.baseUrl,
      target.id,
      trimmed,
      description.value.trim(),
      privacy.value,
    );
    notifyChanged();
    emit("saved");
    emit("close");
  } catch (err) {
    flash(userMessage(err));
  } finally {
    busy.value = false;
  }
}

async function submitDelete() {
  const target = editing.value;
  if (!target) return;
  if (!confirmDelete.value) {
    confirmDelete.value = true;
    return;
  }
  busy.value = true;
  notice.value = "";
  try {
    await library.deletePlaylist(settingsStore.value.baseUrl, target.id);
    notifyChanged();
    emit("saved");
    emit("close");
  } catch (err) {
    flash(userMessage(err));
    confirmDelete.value = false;
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="fixed inset-0 z-40 flex items-center justify-center">
    <div class="absolute inset-0" style="background: rgba(23, 25, 31, 0.55)" @click="emit('close')"></div>

    <section
      class="relative flex max-h-[80vh] w-[420px] flex-col overflow-hidden rounded-[13px]"
      style="background: var(--bg-elev-1); border: 1px solid var(--stroke); box-shadow: 0 20px 56px rgba(0,0,0,0.55)"
      @click.stop
    >
      <header class="flex items-center gap-2 px-4 py-3" style="border-bottom: 1px solid var(--stroke)">
        <ListMusic :size="16" style="color: var(--ok)" />
        <span class="min-w-0 flex-1 truncate text-[13px]" style="color: var(--text-1)">{{ title }}</span>
        <button type="button" class="p-1" style="color: var(--text-2)" aria-label="关闭" @click="emit('close')">
          <X :size="15" />
        </button>
      </header>

      <div class="min-h-0 flex-1 overflow-y-auto px-4 py-3">
        <p v-if="notice" class="mb-2 text-[11.5px]" style="color: var(--theme-1)">{{ notice }}</p>
        <p v-if="error" class="mb-2 text-[11.5px]" style="color: #ff8080">{{ error }}</p>

        <template v-if="mode === 'edit'">
          <label class="text-[12px]" style="color: var(--text-2)">名称</label>
          <input
            v-model="name"
            type="text"
            maxlength="40"
            class="mt-1 w-full rounded-[8px] px-2.5 py-1.5 text-[12.5px] outline-none"
            style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
          />

          <label class="mt-3 block text-[12px]" style="color: var(--text-2)">简介</label>
          <textarea
            v-model="description"
            rows="2"
            maxlength="120"
            class="mt-1 w-full resize-none rounded-[8px] px-2.5 py-1.5 text-[12.5px] outline-none"
            style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
          />

          <label class="mt-3 block text-[12px]" style="color: var(--text-2)">可见范围</label>
          <div class="mt-1 flex items-center gap-1.5">
            <button
              v-for="(meta, index) in privacyMeta"
              :key="meta.label"
              type="button"
              class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[11.5px]"
              :style="
                privacy === index
                  ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid var(--theme-1)'
                  : 'background: var(--bg-elev-2); color: var(--text-3); border: 1px solid var(--stroke)'
              "
              @click="privacy = index"
            >
              <component :is="meta.icon" :size="11" /> {{ meta.label }}
            </button>
          </div>

          <p class="mt-3 text-[11px]" style="color: var(--text-3)">共 {{ editing?.worksCount ?? 0 }} 部作品</p>
        </template>

        <template v-else>
          <div v-if="loading" class="flex flex-col gap-2">
            <div v-for="i in 3" :key="i" class="h-11 animate-pulse rounded-[9px]" style="background: var(--bg-elev-2)" />
          </div>

          <template v-else>
            <p v-if="mode === 'add' && userPlaylists.length" class="mb-2 text-[11.5px]" style="color: var(--text-3)">
              选择已有列表，或新建一个：
            </p>

            <div v-if="!showCreate" class="flex flex-col gap-1.5">
              <button
                v-for="p in userPlaylists"
                :key="p.id"
                type="button"
                class="flex items-center gap-2.5 rounded-[9px] px-2.5 py-2 text-left transition-colors hover:brightness-125 disabled:opacity-50"
                style="background: var(--bg-elev-2); border: 1px solid var(--stroke)"
                :disabled="busy || !hasWorks"
                @click="addTo(p)"
              >
                <div class="h-8 w-8 shrink-0 overflow-hidden rounded-[6px]" style="background: var(--bg-elev-1)">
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
                  <p class="truncate text-[12.5px]" style="color: var(--text-1)">{{ p.name }}</p>
                  <p class="mt-0.5 text-[10.5px]" style="color: var(--text-3)">
                    {{ privacyMeta[p.privacy]?.label || "私密" }} · {{ p.worksCount }} 部
                  </p>
                </div>
                <Plus :size="13" style="color: var(--text-3)" />
              </button>

              <p v-if="!userPlaylists.length" class="py-2 text-[12px]" style="color: var(--text-3)">
                还没有自建播放列表。
              </p>
            </div>

            <template v-if="showCreate || mode === 'create'">
              <label class="text-[12px]" style="color: var(--text-2)">名称</label>
              <input
                v-model="name"
                type="text"
                maxlength="40"
                placeholder="例如：睡前合集"
                class="mt-1 w-full rounded-[8px] px-2.5 py-1.5 text-[12.5px] outline-none"
                style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
              />

              <label class="mt-3 block text-[12px]" style="color: var(--text-2)">简介（可选）</label>
              <textarea
                v-model="description"
                rows="2"
                maxlength="120"
                placeholder="一句话说明这个列表的主题"
                class="mt-1 w-full resize-none rounded-[8px] px-2.5 py-1.5 text-[12.5px] outline-none"
                style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
              />

              <label class="mt-3 block text-[12px]" style="color: var(--text-2)">可见范围</label>
              <div class="mt-1 flex items-center gap-1.5">
                <button
                  v-for="(meta, index) in privacyMeta"
                  :key="meta.label"
                  type="button"
                  class="flex items-center gap-1 rounded-full px-2.5 py-1 text-[11.5px]"
                  :style="
                    privacy === index
                      ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid var(--theme-1)'
                      : 'background: var(--bg-elev-2); color: var(--text-3); border: 1px solid var(--stroke)'
                  "
                  @click="privacy = index"
                >
                  <component :is="meta.icon" :size="11" /> {{ meta.label }}
                </button>
              </div>

              <p v-if="mode === 'add'" class="mt-3 text-[11px]" style="color: var(--text-3)">
                创建后会自动把 {{ workIds.length }} 部作品加入该列表。
              </p>
            </template>
          </template>
        </template>
      </div>

      <footer class="flex shrink-0 items-center gap-2 px-4 py-3" style="border-top: 1px solid var(--stroke)">
        <template v-if="mode === 'edit'">
          <button
            type="button"
            class="rounded-full px-3 py-1.5 text-[12px] disabled:opacity-50"
            style="background: rgba(255,107,107,0.12); border: 1px solid rgba(255,107,107,0.4); color: #ff8080"
            :disabled="busy"
            @click="submitDelete"
          >
            <Trash2 :size="12" class="mr-1 inline" />
            {{ confirmDelete ? "确认删除？" : "删除列表" }}
          </button>
          <span class="flex-1"></span>
          <button
            type="button"
            class="rounded-full px-3 py-1.5 text-[12px]"
            style="background: var(--bg-elev-2); color: var(--text-2)"
            @click="emit('close')"
          >
            取消
          </button>
          <button
            type="button"
            class="rounded-full px-3 py-1.5 text-[12px] disabled:opacity-60"
            style="background: var(--grad); color: #fff"
            :disabled="busy"
            @click="submitEdit"
          >
            保存
          </button>
        </template>

        <template v-else>
          <button
            v-if="!showCreate && mode === 'add'"
            type="button"
            class="rounded-full px-3 py-1.5 text-[12px]"
            style="background: var(--bg-elev-2); color: var(--text-2)"
            @click="showCreate = true"
          >
            <Plus :size="12" class="mr-1 inline" /> 新建列表
          </button>
          <span class="flex-1"></span>
          <button
            type="button"
            class="rounded-full px-3 py-1.5 text-[12px]"
            style="background: var(--bg-elev-2); color: var(--text-2)"
            @click="emit('close')"
          >
            取消
          </button>
          <button
            v-if="showCreate || mode === 'create'"
            type="button"
            class="rounded-full px-3 py-1.5 text-[12px] disabled:opacity-60"
            style="background: var(--grad); color: #fff"
            :disabled="busy"
            @click="submitCreate"
          >
            创建
          </button>
        </template>
      </footer>
    </section>
    </div>
  </Teleport>
</template>
