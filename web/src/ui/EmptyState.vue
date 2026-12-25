<script setup lang="ts">
// Says why an area is empty, with an optional next step in the slot.
defineProps<{ title: string; text?: string }>()
</script>

<template>
  <div class="grid justify-items-start gap-3 rounded border border-hair p-6">
    <p class="text-lg font-bold">{{ title }}</p>
    <p v-if="text" class="max-w-prose text-muted">{{ text }}</p>
    <slot />
  </div>
</template>
