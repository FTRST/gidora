<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from '../ui/AppIcon.vue'
import { useNames } from './names'
import { contrastInk, isPriorityColour, neutralColour } from './priorityColours'
import { priorityIcons } from './priorityIcons'

// A priority with its colour behind its name, and its drawing where there is room.
// The name is always written out: colour is never the only difference.
const props = withDefaults(defineProps<{
  priority?: { name?: string; statusColor?: string; avatarId?: number }
  showIcon?: boolean
}>(), { showIcon: true })
const name = useNames()
const colour = computed(() => isPriorityColour(props.priority?.statusColor ?? '') ? props.priority!.statusColor! : neutralColour)
const ink = computed(() => contrastInk(colour.value))
const drawing = computed(() => (priorityIcons[(props.priority?.avatarId ?? 1) - 1] ?? priorityIcons[0]!).icon)
</script>

<template>
  <span class="inline-flex min-w-0 max-w-full items-center gap-1 align-bottom">
    <AppIcon v-if="showIcon" :name="drawing" />
    <span class="min-w-0 rounded px-1.5 wrap-anywhere" :style="{ backgroundColor: colour, color: ink }"><bdi>{{ name('priority', priority?.name) }}</bdi></span>
  </span>
</template>
