<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from '../ui/AppIcon.vue'
import { useNames } from './names'
import { typeIcons } from './typeIcons'

// An issue type with its icon.
const props = defineProps<{ type?: { name?: string; avatarId?: number } }>()
const name = useNames()
const icon = computed(() => (typeIcons[(props.type?.avatarId ?? 1) - 1] ?? typeIcons[0]!).icon)
</script>

<template>
  <span class="inline-flex min-w-0 max-w-full items-center gap-1 align-bottom"><AppIcon :name="icon" /><bdi class="min-w-0 wrap-anywhere">{{ name('type', type?.name) }}</bdi></span>
</template>
