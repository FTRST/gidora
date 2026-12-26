<script setup lang="ts">
import type { Schemas } from '../api/client'
import { useNames } from './names'

defineProps<{ status: Schemas['StatusDetails'] }>()
const name = useNames()
const colors: Record<string, string> = {
  done: 'border-selected-rule bg-selected text-selected-ink',
  indeterminate: 'border-rule bg-bg text-ink',
}
</script>

<template>
  <span class="inline-block rounded border px-2 font-bold" :class="colors[status.statusCategory?.key ?? ''] ?? 'border-transparent bg-tag text-ink'"><bdi>{{ name('status', status.name) }}</bdi></span>
</template>
