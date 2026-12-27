<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { pageTitle } from '../app/title'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import SeriesChart, { type Series } from '../ui/SeriesChart.vue'
import ReportIssues from './ReportIssues.vue'
import SprintHeader from './SprintHeader.vue'
import { burndown, type Count, type SprintReport, type Work } from './burndown'
import { useEstimates } from './estimates'
import { toDay } from './sprints'

const { t, n } = useI18n()
const route = useRoute()
const router = useRouter()
const { formatDate, formatDay, formatShort } = useDates()
const { show } = useEstimates()
const id = computed(() => String(route.params.id))
const report = shallowRef<SprintReport>()
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const retry = ref(0)

watch([id, retry], async ([sprintId], _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => controller.abort())
  report.value = undefined
  status.value = 'loading'
  // Some browsers don't know the zone, or name one that no list has.
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
  const timeZone = !zone || zone === 'Etc/Unknown' ? 'UTC' : zone
  try {
    const { data, response } = await api.GET('/rest/gidora/1/sprint/{sprintId}/report', {
      signal: controller.signal, params: { path: { sprintId: Number(sprintId) }, query: { timeZone } },
    })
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
const choices = computed(() => [{ value: 'estimates', label: t('estimate.title') }, { value: 'issues', label: t('roles.issues') }])
const choose = (value: string) => router.replace({ query: value === 'issues' ? { by: value } : {} })

const labels = computed(() => [
  { short: t('report.start'), long: t('report.start') },
  ...report.value!.days.map(({ day }) => ({ short: formatShort(day), long: formatDate(day) })),
])
const series = computed<Series[]>(() => {
  const { open, finished, guideline } = burndown(report.value!, by.value)
  return [
    { name: t('report.openWork'), values: open, look: 'main' },
    { name: t('report.finishedWork'), values: finished, look: 'done' },
    ...(guideline ? [{ name: t('report.guideline'), values: guideline, look: 'guide' as const }] : []),
  ]
})
/** The newest numbers. */
const latest = computed(() => report.value?.days.findLast((d) => d.progress)?.progress)
const empty = computed(() => ![report.value?.atStart, ...report.value?.days.map((d) => d.progress) ?? []].some((p) => p && p.open.issues + p.finished.issues))
const write = (work: Work) => by.value === 'issues' ? n(work.issues)
  : show(work.estimate ?? '0') + (work.missing ? ` (${t('estimate.missing', { count: work.missing })})` : '')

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
/** Says from when the report counts, if the dates of the sprint would mislead. */
const began = computed(() => {
  const { start, recorded, sprint } = report.value!
  if (!start) return ''
  if (!recorded) return t('report.fromDate')
  return toDay(start) === toDay(sprint.startDate) ? '' : t('report.fromStart', { date: formatDay(start) })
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
      <p v-if="began">{{ began }}</p>
    </div>
    <div class="grid gap-8">
      <EmptyState v-if="report.noBurndown" :title="t(report.noBurndown === 'notStarted' ? 'report.notStarted' : 'report.noBurndown')"
        :text="t({ notStarted: 'report.notStartedText', unknown: 'report.unknown', tooLong: 'report.tooLong' }[report.noBurndown])" />
      <EmptyState v-else-if="empty" quiet :title="t('sprint.empty')" />
      <section v-else class="min-w-0">
        <h2 class="mb-3 text-lg">{{ t('report.burndown') }}</h2>
        <FormRow v-if="report.field" class="max-w-md">
          <FormField :label="t('report.by')"><SelectInput :model-value="by" :options="choices" @update:model-value="choose" /></FormField>
        </FormRow>
        <p v-if="latest" class="mb-3 wrap-anywhere">{{ t('report.latest', { open: write(latest.open), finished: write(latest.finished) }) }}</p>
        <SeriesChart :title="t('report.burndown')" :axis="t('report.day')" :labels="labels" :series="series" />
        <p v-if="report.plannedDay" class="mt-3 max-w-prose text-muted">{{ t('report.guidelineAbout') }}</p>
      </section>
      <ReportIssues v-for="list in lists" :key="list.title" v-bind="list" />
    </div>
  </template>
</template>
