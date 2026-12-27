<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useDates } from '../app/dates'
import AppButton from '../ui/AppButton.vue'
import { sprintActions, type Sprint, type SprintAction } from './sprints'

// `count` is text, because a list that isn't complete shows a plus.
// `report` is the address of its report.
// `steps` are the ways in which it can swap places: -1 is up and 1 is down.
defineProps<{ sprint: Sprint; count?: string; estimate?: string; actions: SprintAction[]; steps?: (-1 | 1)[]; report?: string }>()
const emit = defineEmits<{ act: [action: SprintAction]; move: [step: -1 | 1] }>()
const { t } = useI18n()
const { formatDay } = useDates()
</script>

<template>
  <div class="mb-3 grid gap-2 border-b-4 border-rule py-2">
    <div class="flex flex-wrap items-center gap-2">
      <h2 tabindex="-1" class="min-w-0 wrap-anywhere"><bdi>{{ sprint.name }}</bdi></h2>
      <span class="rounded bg-tag px-2">{{ t({ closed: 'sprint.closed', active: 'sprint.active', future: 'sprint.future' }[sprint.state]) }}</span>
      <span v-if="count" class="ms-auto rounded bg-tag px-2">{{ count }}</span>
    </div>
    <p v-if="estimate" class="text-muted wrap-anywhere">{{ estimate }}</p>
    <p v-if="sprint.goal" class="max-w-prose whitespace-pre-line wrap-anywhere"><bdi>{{ sprint.goal }}</bdi></p>
    <p v-if="sprint.startDate || sprint.endDate || sprint.completeDate" class="flex flex-wrap gap-x-3 text-muted">
      <span v-if="sprint.startDate">{{ t('sprint.from', { date: formatDay(sprint.startDate) }) }}</span>
      <span v-if="sprint.endDate">{{ t('sprint.until', { date: formatDay(sprint.endDate) }) }}</span>
      <span v-if="sprint.completeDate">{{ t('sprint.completedOn', { date: formatDay(sprint.completeDate) }) }}</span>
    </p>
    <div v-if="actions.length || report" class="flex flex-wrap gap-x-4 gap-y-2">
      <AppButton v-for="action in actions" :key="action" :aria-label="`${t(sprintActions[action].label)} · ${sprint.name}`" @click="emit('act', action)">
        {{ t(sprintActions[action].label) }}
      </AppButton>
      <AppButton v-for="step in steps" :key="step" :data-step="step" :aria-label="`${t(step < 0 ? 'workflow.up' : 'workflow.down')} · ${sprint.name}`" @click="emit('move', step)">
        {{ t(step < 0 ? 'workflow.up' : 'workflow.down') }}
      </AppButton>
      <RouterLink v-if="report" class="inline-flex min-h-11 items-center font-bold text-accent underline" :aria-label="`${t('report.title')} · ${sprint.name}`" :to="report">{{ t('report.title') }}</RouterLink>
    </div>
  </div>
</template>
