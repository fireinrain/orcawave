<script setup lang="ts">
import { LayoutGrid, Rows3, Rows4 } from "@lucide/vue";
import type { ViewMode } from "../../lib/viewMode";

defineProps<{ mode: ViewMode }>();
const emit = defineEmits<{ change: [mode: ViewMode] }>();
</script>

<template>
  <div
    class="flex items-center gap-0.5 rounded-full p-0.5"
    style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
  >
    <button
      type="button"
      class="flex h-6 w-6 items-center justify-center rounded-full transition-colors"
      :style="mode === 'grid' ? 'background: var(--bg-elev-2); color: var(--text-1)' : 'color: var(--text-3)'"
      aria-label="网格视图"
      title="网格视图"
      @click="emit('change', 'grid')"
    >
      <LayoutGrid :size="13" />
    </button>
    <button
      type="button"
      class="flex h-6 w-6 items-center justify-center rounded-full transition-colors"
      :style="mode === 'compact' ? 'background: var(--bg-elev-2); color: var(--text-1)' : 'color: var(--text-3)'"
      aria-label="紧凑视图"
      title="紧凑视图"
      @click="emit('change', 'compact')"
    >
      <Rows4 :size="13" />
    </button>
    <button
      type="button"
      class="flex h-6 w-6 items-center justify-center rounded-full transition-colors"
      :style="mode === 'list' ? 'background: var(--bg-elev-2); color: var(--text-1)' : 'color: var(--text-3)'"
      aria-label="列表视图"
      title="列表视图"
      @click="emit('change', 'list')"
    >
      <Rows3 :size="13" />
    </button>
  </div>
</template>
