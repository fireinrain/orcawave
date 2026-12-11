<script setup lang="ts">
import { Inbox } from "@lucide/vue";

withDefaults(
  defineProps<{
    title: string;
    description?: string;
    actionLabel?: string;
  }>(),
  { description: "", actionLabel: "" },
);

const emit = defineEmits<{ action: [] }>();
</script>

<template>
  <div class="flex flex-col items-center justify-center gap-3 py-16 text-center">
    <div
      class="flex h-14 w-14 items-center justify-center rounded-full"
      style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
    >
      <Inbox :size="22" style="color: var(--text-3)" />
    </div>
    <p class="text-[15px]" style="color: var(--text-2)">{{ title }}</p>
    <p v-if="description" class="max-w-sm text-[13px]" style="color: var(--text-3)">
      {{ description }}
    </p>
    <button
      v-if="actionLabel"
      type="button"
      class="mt-1 rounded-full px-4 py-1.5 text-[13px] transition-colors"
      style="background: var(--bg-elev-2); border: 1px solid var(--stroke); color: var(--text-1)"
      @click="emit('action')"
    >
      {{ actionLabel }}
    </button>
  </div>
</template>
