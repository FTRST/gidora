<script setup lang="ts">
import { useTemplateRef } from 'vue'
import AppIcon, { type IconName } from './AppIcon.vue'

defineProps<{ icon: IconName; label: string }>()
const button = useTemplateRef('button')
defineExpose({ focus: () => button.value?.focus() })
</script>

<template>
  <button
    ref="button"
    type="button"
    :aria-label="label"
    :title="label"
    class="inline-flex size-11 shrink-0 cursor-pointer items-center justify-center rounded border border-transparent hover:border-current"
  >
    <AppIcon :name="icon" />
  </button>
</template>
