<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useDates } from '../app/dates'
import AppButton from '../ui/AppButton.vue'
import { sprintActions, type Sprint, type SprintAction } from './sprints'

// `count` is text, because a list that isn't complete shows a plus.
defineProps<{ sprint: Sprint; count?: string; actions: SprintAction[] }>()
const emit = defineEmits<{ act: [action: SprintAction] }>()
const { t } = useI18n()
const { formatDay } = useDates()
</script>

<template>
  <div class="mb-3 grid gap-2 border-b-4 border-rule py-2">
    <div class="flex flex-wrap items-center gap-2">
      <h2 tabindex="-1" class="min-w-0 wrap-anywhere"><bdi>{{ sprint.name }}</bdi></h2>
      <span class="rounded bg-tag px-2">{{ t(sprint.state === 'active' ? 'sprint.active' : 'sprint.future') }}</span>
      <span v-if="count" class="ms-auto rounded bg-tag px-2">{{ count }}</span>
    </div>
    <p v-if="sprint.goal" dir="auto" class="max-w-prose whitespace-pre-line wrap-anywhere">{{ sprint.goal }}</p>
    <p v-if="sprint.startDate || sprint.endDate" class="flex flex-wrap gap-x-3 text-muted">
      <span v-if="sprint.startDate">{{ t('sprint.from', { date: formatDay(sprint.startDate) }) }}</span>
      <span v-if="sprint.endDate">{{ t('sprint.until', { date: formatDay(sprint.endDate) }) }}</span>
    </p>
    <div v-if="actions.length" class="flex flex-wrap gap-2">
      <AppButton v-for="action in actions" :key="action" :aria-label="`${t(sprintActions[action].label)} · ${sprint.name}`" @click="emit('act', action)">
        {{ t(sprintActions[action].label) }}
      </AppButton>
    </div>
  </div>
</template>
