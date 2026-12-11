<script setup lang="ts">
import { onMounted, onUnmounted, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { Search, Moon, PanelRight, Keyboard, ChevronLeft, ChevronRight, Settings } from "@lucide/vue";
import { usePlayerStore } from "../stores/player";
import { formatCountdown } from "../lib/format";

const props = withDefaults(defineProps<{ panelOpen?: boolean }>(), { panelOpen: true });
const emit = defineEmits<{ togglePanel: [] }>();

const router = useRouter();
const route = useRoute();

function goBack() {
  if (window.history.length > 1) router.back();
}

function goForward() {
  router.forward();
}
const playerStore = usePlayerStore();
const keyword = ref("");
const helpOpen = ref(false);
const inputRef = ref<HTMLInputElement | null>(null);

function submit() {
  const q = keyword.value.trim();
  if (!q) return;
  router.push({ path: "/search", query: { q } });
}

function focusSearch() {
  inputRef.value?.focus();
  inputRef.value?.select();
}

const shortcuts: Array<{ keys: string; label: string }> = [
  { keys: "⌘K", label: "聚焦搜索框" },
  { keys: "空格", label: "播放 / 暂停" },
  { keys: "⌘→ / ⌘←", label: "下一轨 / 上一轨" },
  { keys: "⌘↑ / ⌘↓", label: "音量加减 5%" },
  { keys: "⌘D", label: "收藏当前作品" },
  { keys: "⌘L", label: "当前作品加入队列" },
  { keys: "S", label: "开启 30 分钟睡眠定时" },
  { keys: "Esc", label: "退出沉浸播放页" },
];

function onGlobalKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
    event.preventDefault();
    focusSearch();
    return;
  }
  if (event.key === "Escape" && helpOpen.value) helpOpen.value = false;
}

onMounted(() => window.addEventListener("keydown", onGlobalKeydown));
onUnmounted(() => window.removeEventListener("keydown", onGlobalKeydown));
</script>

<template>
  <header
    class="flex h-12 shrink-0 items-center gap-3 px-4"
    style="border-bottom: 1px solid var(--stroke); --wails-draggable: drag"
  >
    <span class="text-[13px] font-semibold tracking-wide" style="color: var(--text-2)">OrcaWave</span>

    <div class="ml-2 flex items-center gap-1" style="--wails-draggable: no-drag">
      <button
        type="button"
        class="flex h-7 w-7 items-center justify-center rounded-full"
        style="background: var(--bg-elev-1); color: var(--text-2)"
        aria-label="返回上一页"
        title="返回上一页"
        @click="goBack"
      >
        <ChevronLeft :size="14" />
      </button>
      <button
        type="button"
        class="flex h-7 w-7 items-center justify-center rounded-full"
        style="background: var(--bg-elev-1); color: var(--text-2)"
        aria-label="前进到下一页"
        title="前进到下一页"
        @click="goForward"
      >
        <ChevronRight :size="14" />
      </button>
    </div>

    <form class="ml-4 flex flex-1 items-center" style="--wails-draggable: no-drag" @submit.prevent="submit">
      <div
        class="flex w-full max-w-[380px] items-center gap-2 rounded-full px-3 py-1.5"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
      >
        <Search :size="15" style="color: var(--text-3)" />
        <input
          ref="inputRef"
          v-model="keyword"
          type="search"
          placeholder="搜索作品 / RJ 号 / 标签 (⌘K)"
          class="w-full bg-transparent text-[13px] outline-none placeholder:text-[13px]"
          style="color: var(--text-1); border: none"
        />
      </div>
    </form>

    <div class="flex items-center gap-3" style="--wails-draggable: no-drag">
      <span
        v-if="playerStore.state.SleepEndsAt"
        class="flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[12px]"
        style="background: var(--bg-elev-1); color: var(--text-2)"
      >
        <Moon :size="13" />
        {{ formatCountdown(playerStore.state.SleepEndsAt) }}
      </span>
      <button
        type="button"
        class="flex h-7 w-7 items-center justify-center rounded-full max-[980px]:hidden"
        :style="props.panelOpen ? 'background: var(--bg-elev-2); color: var(--theme-1)' : 'background: var(--bg-elev-1); color: var(--text-2)'"
        :aria-label="props.panelOpen ? '收起正在播放侧栏' : '展开正在播放侧栏'"
        :aria-pressed="props.panelOpen"
        @click="emit('togglePanel')"
      >
        <PanelRight :size="14" />
      </button>
      <div class="relative">
        <button
          type="button"
          class="flex h-7 w-7 items-center justify-center rounded-full"
          :style="helpOpen ? 'background: var(--bg-elev-2); color: var(--theme-1)' : 'background: var(--bg-elev-1); color: var(--text-2)'"
          aria-label="快捷键说明"
          :aria-expanded="helpOpen"
          @click="helpOpen = !helpOpen"
        >
          <Keyboard :size="14" />
        </button>
        <div
          v-if="helpOpen"
          class="absolute right-0 top-9 z-50 w-[248px] rounded-xl p-3 shadow-lg"
          style="background: var(--bg-elev-2); border: 1px solid var(--stroke)"
          role="dialog"
          aria-label="快捷键说明"
        >
          <p class="mb-2 text-[12px] font-medium" style="color: var(--text-1)">键盘快捷键</p>
          <ul class="flex flex-col gap-1.5">
            <li
              v-for="item in shortcuts"
              :key="item.keys"
              class="flex items-center justify-between gap-3 text-[11.5px]"
            >
              <span style="color: var(--text-2)">{{ item.label }}</span>
              <kbd
                class="shrink-0 rounded px-1.5 py-0.5 font-mono text-[11px]"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-3)"
              >
                {{ item.keys }}
              </kbd>
            </li>
          </ul>
        </div>
      </div>
      <button
        type="button"
        class="flex h-7 w-7 items-center justify-center rounded-full"
        :style="
          route.name === 'settings'
            ? 'background: var(--bg-elev-2); color: var(--theme-1)'
            : 'background: var(--bg-elev-1); color: var(--text-2)'
        "
        aria-label="设置"
        title="设置"
        :aria-current="route.name === 'settings' ? 'page' : undefined"
        @click="router.push('/settings')"
      >
        <Settings :size="14" />
      </button>
    </div>
  </header>
</template>