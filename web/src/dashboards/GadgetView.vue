<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import EmptyState from '../ui/EmptyState.vue'
import type { Content, Problem } from './content'
import CountList from './CountList.vue'
import ReportView from './ReportView.vue'
import IssueList from './IssueList.vue'

// One part of a dashboard. The slot holds its menu. Two can have the same title,
// so this is no landmark.
const props = defineProps<{ title: string; state?: Content | Problem; busy?: boolean; own?: boolean }>()
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
const id = useId()
const problems: Record<Problem, [title: string, text?: string]> = {
  board: ['boards.notFound', 'dashboard.boardUnavailable'],
  sprint: ['report.notFound', 'report.notFoundText'],
  active: ['sprint.none'],
  closed: ['sprint.closedNone'],
  noWork: ['dashboard.noWork'],
  noIssues: ['dashboard.noIssues'],
  noChanges: ['dashboard.noChanges'],
  emptySprint: ['sprint.empty'],
  notStarted: ['report.notStarted', 'report.notStartedText'],
  unknown: ['report.noBurndown', 'report.unknown'],
  tooLong: ['report.noBurndown', 'report.tooLong'],
  missing: ['dashboard.filterHidden', 'dashboard.filterHiddenText'],
  refused: ['filter.hidden', 'filter.hiddenText'],
  slow: ['dashboard.slow', 'dashboard.slowText'],
  failed: ['error.title', 'error.text'],
  unset: ['dashboard.unset'],
  later: ['dashboard.later'],
}
function text(problem: Problem) {
  const key = problem === 'unset' && props.own ? 'dashboard.unsetOwn' : problems[problem][1]
  return key && t(key)
}
</script>

<template>
  <article :aria-labelledby="id" :aria-busy="busy" class="min-w-0 rounded border border-rule wrap-anywhere">
    <header class="flex items-start gap-2 border-b border-hair ps-4 pe-1">
      <h2 :id="id" tabindex="-1" dir="auto" class="min-w-0 grow py-2 text-lg tracking-normal normal-case">{{ title }}</h2>
      <slot />
    </header>
    <div class="p-4" :class="{ 'min-h-40': !state }">
      <template v-if="!state"><LoadingSpinner v-if="busy" /></template>
      <EmptyState v-else-if="typeof state === 'string'" quiet class="border-0 p-0!" :title="t(problems[state][0])"
        :text="text(state)">
        <p v-if="own && !['unset', 'later', 'failed'].includes(state)">{{ t('dashboard.chooseAgain') }}</p>
        <AppButton v-if="state !== 'unset' && state !== 'later'" :aria-describedby="id" @click="emit('retry')">{{ t('error.retry') }}</AppButton>
      </EmptyState>
      <p v-else-if="state.kind === 'text'" dir="auto" class="whitespace-pre-wrap">{{ state.text }}</p>
      <IssueList v-else-if="state.kind === 'issues'" :content="state" />
      <CountList v-else-if="state.kind === 'counts'" :content="state" />
      <ReportView v-else :report="state" :heading="id" />
    </div>
  </article>
</template>
