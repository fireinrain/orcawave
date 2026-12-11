<script setup lang="ts">
import { computed, ref } from "vue";
import { useRouter } from "vue-router";
import { useSettingsStore } from "../stores/settings";
import {
  Compass,
  Search,
  Heart,
  History,
  Download,
  Settings as SettingsIcon,
  PanelLeftClose,
  PanelLeftOpen,
} from "@lucide/vue";

const router = useRouter();
const settingsStore = useSettingsStore();

const COLLAPSE_KEY = "orcawave.sidebarCollapsed";

function loadCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSE_KEY) === "1";
  } catch {
    return false;
  }
}

const collapsed = ref(loadCollapsed());

function toggleCollapsed() {
  collapsed.value = !collapsed.value;
  try {
    localStorage.setItem(COLLAPSE_KEY, collapsed.value ? "1" : "0");
  } catch {
    // 存储不可用时仅保留内存状态
  }
}

type Item = { label: string; to: string; icon: unknown };

const items: Item[] = [
  { label: "发现", to: "/discover", icon: Compass },
  { label: "搜索", to: "/search", icon: Search },
  { label: "收藏", to: "/favorites", icon: Heart },
  { label: "历史", to: "/history", icon: History },
  { label: "下载", to: "/downloads", icon: Download },
];

const currentPath = computed(() => router.currentRoute.value.path);

const sourceLabel = computed(() => {
  const url = settingsStore.value.baseUrl;
  if (!url) return "未配置数据源";
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
});

function isActive(to: string) {
  const path = currentPath.value;
  if (to === "/discover") return path === "/" || path.startsWith("/discover");
  return path === to || path.startsWith(`${to}/`);
}
</script>

<template>
  <aside
    class="flex h-full shrink-0 flex-col overflow-y-auto py-3 transition-[width] duration-200"
    :class="collapsed ? 'w-[72px] px-2' : 'w-[208px] px-3 max-[1279px]:w-[184px] max-[1079px]:w-[72px]'"
    style="background: var(--color-sidebar); border-right: 1px solid var(--color-border)"
  >
    <div class="mb-3 flex items-center gap-2.5" :class="collapsed ? 'justify-center px-0' : 'px-3'">
      <span
        class="flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px] text-[13px] font-semibold"
        style="background: var(--color-accent); color: #fff"
        >O</span
      >
      <span v-if="!collapsed" class="truncate text-[14px] font-semibold" style="color: var(--text-1)">
        OrcaWave
      </span>
    </div>

    <nav class="flex flex-col gap-0.5">
      <RouterLink
        v-for="item in items"
        :key="item.label"
        :to="item.to"
        class="flex items-center gap-2.5 rounded-[8px] py-2 text-[13.5px] transition-colors"
        :class="collapsed ? 'justify-center px-0' : 'px-3'"
        :title="collapsed ? item.label : undefined"
        :style="
          isActive(item.to)
            ? 'background: var(--bg-elev-2); color: var(--text-1)'
            : 'color: var(--text-2)'
        "
      >
        <component :is="item.icon" :size="17" />
        <span v-if="!collapsed">{{ item.label }}</span>
      </RouterLink>
    </nav>

    <div class="flex-1"></div>

    <div
      v-if="!collapsed"
      class="mb-2 flex items-center gap-1.5 px-3 text-[11.5px]"
      style="color: var(--text-3)"
      :title="sourceLabel"
    >
      <span class="h-1.5 w-1.5 shrink-0 rounded-full" style="background: var(--ok)"></span>
      <span class="truncate">{{ sourceLabel }}</span>
    </div>

    <RouterLink
      to="/settings"
      class="flex items-center gap-2.5 rounded-[8px] py-2 text-[13.5px]"
      :class="collapsed ? 'justify-center px-0' : 'px-3'"
      :title="collapsed ? '设置' : undefined"
      :style="
        currentPath.startsWith('/settings')
          ? 'background: var(--bg-elev-2); color: var(--text-1)'
          : 'color: var(--text-2)'
      "
    >
      <SettingsIcon :size="17" />
      <span v-if="!collapsed">设置</span>
    </RouterLink>

    <button
      type="button"
      class="mt-1 flex items-center gap-2.5 rounded-[8px] py-2 text-[12.5px] transition-colors"
      :class="collapsed ? 'justify-center px-0' : 'px-3'"
      style="color: var(--text-3); background: transparent; border: 0"
      :title="collapsed ? '展开侧边栏' : '折叠侧边栏'"
      @click="toggleCollapsed"
    >
      <PanelLeftOpen v-if="collapsed" :size="17" />
      <PanelLeftClose v-else :size="17" />
      <span v-if="!collapsed">折叠</span>
    </button>
  </aside>
</template>
