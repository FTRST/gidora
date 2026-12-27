<script setup lang="ts">
import type { Schemas } from '../api/client'
import StatusTag from './StatusTag.vue'
import TypeName from './TypeName.vue'

// Another issue in a list on the page of an issue. The ID is that of its link.
defineProps<{ id: string; issue: Pick<Schemas['LinkedIssue'], 'key' | 'fields'> }>()
</script>

<template>
  <div class="flex min-w-0 grow flex-wrap items-center gap-x-3 gap-y-1">
    <RouterLink :id="id" :to="`/browse/${issue.key}`" class="inline-flex min-h-6 min-w-0 items-center text-accent underline wrap-anywhere hover:text-accent-hover">
      <span class="min-w-0"><bdi class="font-bold">{{ issue.key }}</bdi> <bdi>{{ issue.fields?.summary }}</bdi></span>
    </RouterLink>
    <TypeName class="text-sm text-muted" :type="issue.fields?.issuetype" />
    <StatusTag v-if="issue.fields?.status" class="text-sm" :status="issue.fields.status" />
  </div>
</template>
