<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// Says how many issues have a priority that a change would take from their project.
defineProps<{ count: number; jql: string }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="count" role="alert">
    <p class="font-bold text-accent">{{ t('priorities.inTheWay', { count }) }}</p>
    <RouterLink :to="{ path: '/search', query: { jql } }" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('sprint.showIssues') }}</RouterLink>
  </div>
</template>
