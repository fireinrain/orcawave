<script setup lang="ts">
import { AlertTriangle } from "@lucide/vue";

withDefaults(
  defineProps<{
    message: string;
    retryLabel?: string;
    actionLabel?: string;
  }>(),
  { retryLabel: "重试", actionLabel: "" },
);

const emit = defineEmits<{ retry: []; action: [] }>();
</script>

<template>
  <div class="flex flex-col items-center justify-center gap-3 py-16 text-center">
    <div
      class="flex h-14 w-14 items-center justify-center rounded-full"
      style="background: rgba(225, 109, 120, 0.12); border: 1px solid rgba(225, 109, 120, 0.3)"
    >
      <AlertTriangle :size="22" style="color: var(--color-err)" />
    </div>
    <p class="max-w-md text-[13px] leading-relaxed" style="color: var(--text-2)">{{ message }}</p>
    <div class="mt-1 flex items-center gap-2">
      <button
        type="button"
        class="rounded-full px-4 py-1.5 text-[13px]"
        style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
        @click="emit('retry')"
      >
        {{ retryLabel }}
      </button>
      <button
        v-if="actionLabel"
        type="button"
        class="rounded-full px-4 py-1.5 text-[13px]"
        style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
        @click="emit('action')"
      >
        {{ actionLabel }}
      </button>
    </div>
  </div>
</template>