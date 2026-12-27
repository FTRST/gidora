<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type { Schemas } from '../api/client'
import { pageTitle } from '../app/title'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import ReportIssues from './ReportIssues.vue'
import SprintHeader from './SprintHeader.vue'
import BurndownChart from './BurndownChart.vue'
import type { Count, SprintReport } from './burndown'
import { sprintReport } from './progress'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const id = computed(() => String(route.params.id))
const report = shallowRef<SprintReport>()
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const retry = ref(0)

watch([id, retry], async ([sprintId], _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => controller.abort())
  report.value = undefined
  status.value = 'loading'
  try {
    const { data, response } = await sprintReport(Number(sprintId), controller.signal)
    if (controller.signal.aborted) return
    if (!data && response.status !== 404) throw new Error()
    report.value = data
    status.value = data ? 'ready' : 'missing'
    pageTitle.value = data ? `${data.sprint.name} · ${data.projectKey}` : ''
  } catch {
    if (!controller.signal.aborted) status.value = 'failed'
  }
}, { immediate: true })

const by = computed<Count>(() => report.value?.field && route.query.by !== 'issues' ? 'estimates' : 'issues')
const choose = (value: string) => router.replace({ query: value === 'issues' ? { by: value } : {} })

type Issue = Schemas['SprintReportIssue']
const late = (issue: Issue) => issue.added ? t('report.addedTag') : ''
const outcome = (issue: Issue) => t({ finished: 'report.finishedTag', unfinished: 'report.unfinishedTag', removed: 'report.removedTag' }[issue.outcome])
const lists = computed(() => {
  const { issues, totals } = report.value!
  if (!issues || !totals) return []
  const of = (what: Issue['outcome']) => issues.filter((i) => i.outcome === what)
  return [
    { title: t('report.finished'), issues: of('finished'), work: totals.finished, tag: late },
    { title: t('report.unfinished'), issues: of('unfinished'), work: totals.unfinished, tag: late },
    // Without a known start, nobody knows what changed since.
    ...(totals.added ? [{ title: t('report.added'), issues: issues.filter((i) => i.added), work: totals.added, tag: outcome }] : []),
    ...(totals.removed ? [{ title: t('report.removed'), issues: of('removed'), work: totals.removed, tag: late }] : []),
  ]
})
</script>

<template>
  <PageHeader :title="t('report.title')">
    <template v-if="report">
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/board', query: { project: report.projectKey } }">{{ t('nav.board') }}</RouterLink>
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${report.projectKey}/sprints`">{{ t('sprint.closedTitle') }}</RouterLink>
    </template>
  </PageHeader>
  <LoadingSpinner v-if="status === 'loading'" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="retry++">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <EmptyState v-else-if="status === 'missing'" :title="t('report.notFound')" :text="t('report.notFoundText')" />
  <template v-else-if="report">
    <SprintHeader :sprint="report.sprint" :actions="[]" />
    <div class="mb-6 grid max-w-prose gap-2">
      <p>{{ t('report.about') }}</p>
      <p v-if="report.guessed">{{ t('report.imported') }}</p>
    </div>
    <div class="grid gap-8">
      <BurndownChart :report="report" :by="by" @choose="choose" />
      <ReportIssues v-for="list in lists" :key="list.title" v-bind="list" />
    </div>
  </template>
</template>
