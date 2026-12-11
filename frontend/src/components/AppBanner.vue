<script setup lang="ts">
import { computed } from "vue";
import { WifiOff, AlertTriangle, Info, X } from "@lucide/vue";
import { useNoticeStore } from "../stores/notice";
import { offline } from "../lib/network";

const notice = useNoticeStore();

const visible = computed(() => offline.value || notice.message !== "");

const text = computed(() =>
  offline.value ? "离线模式：站点暂不可达，仅显示本地已下载内容。" : notice.message,
);

const tone = computed(() => {
  if (offline.value) return { color: "var(--text-2)", bg: "var(--bg-elev-1)", icon: WifiOff };
  if (notice.kind === "error") return { color: "var(--color-err)", bg: "rgba(225,109,120,0.10)", icon: AlertTriangle };
  if (notice.kind === "warn") return { color: "var(--theme-1)", bg: "rgba(146,119,232,0.10)", icon: AlertTriangle };
  return { color: "var(--text-2)", bg: "var(--bg-elev-1)", icon: Info };
});
</script>

<template>
  <div
    v-if="visible"
    class="flex shrink-0 items-center gap-2 px-4 py-1.5 text-[12px]"
    :style="`background: ${tone.bg}; color: ${tone.color}; border-bottom: 1px solid var(--stroke)`"
    role="status"
    aria-live="polite"
  >
    <component :is="tone.icon" :size="13" />
    <span class="min-w-0 flex-1 truncate">{{ text }}</span>
    <button
      v-if="!offline"
      type="button"
      class="rounded p-0.5 opacity-70 hover:opacity-100"
      aria-label="关闭提示"
      @click="notice.clear()"
    >
      <X :size="12" />
    </button>
  </div>
</template>