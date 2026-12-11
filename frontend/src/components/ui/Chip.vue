<script setup lang="ts">
withDefaults(defineProps<{ label: string; active?: boolean }>(), { active: false });
const emit = defineEmits<{ click: [] }>();
</script>

<template>
  <button
    type="button"
    class="rounded-full px-2.5 py-1 text-[11.5px] transition-colors"
    :style="
      active
        ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
        : 'background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-3)'
    "
    @click="emit('click')"
  >
    {{ label }}
  </button>
</template>
