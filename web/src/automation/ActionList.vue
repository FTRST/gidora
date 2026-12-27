<script setup lang="ts">
import { useActionText, type Action, type ActionNames } from '../workflows/actions'

const props = defineProps<{ actions: Action[]; names: ActionNames }>()
const text = useActionText(() => props.names)
</script>

<template>
  <ol class="list-inside list-decimal"><li v-for="(action, n) in actions" :key="n">{{ text.action(action) }}</li></ol>
</template>
