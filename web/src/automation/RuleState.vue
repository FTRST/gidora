<script setup lang="ts">
import { computed } from 'vue'
import type { Rule } from './rules'
import { useRuleState } from './rules'
import ServerText from './ServerText.vue'

const props = defineProps<{ rule: Rule }>()
const { state } = useRuleState()
const now = computed(() => state(props.rule))
</script>

<template>
  <div class="border-s-4 ps-3" :class="rule.stopped ? 'border-accent' : 'border-rule'">
    <p class="font-bold">{{ now.title }}</p>
    <p v-if="now.help">{{ now.help }}</p>
    <ServerText :text="now.problem" />
  </div>
</template>
