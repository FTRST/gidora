<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDates } from '../app/dates'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import SelectInput from '../ui/SelectInput.vue'
import SeriesChart, { type Series } from '../ui/SeriesChart.vue'
import { burndown, emptySprint, type Count, type SprintReport, type Work } from './burndown'
import { useEstimates } from './estimates'
import { toDay } from './sprints'

const { report, by, compact } = defineProps<{ report: SprintReport; by: Count; compact?: boolean }>()
const emit = defineEmits<{ choose: [value: string] }>()
const { t, n } = useI18n()
const { formatDate, formatDay, formatShort } = useDates()
const { show } = useEstimates()
const choices = computed(() => [{ value: 'estimates', label: t('estimate.title') }, { value: 'issues', label: t('roles.issues') }])
const labels = computed(() => [
  { short: t('report.start'), long: t('report.start') },
  ...report.days.map(({ day }) => ({ short: formatShort(day), long: formatDate(day) })),
])
const series = computed<Series[]>(() => {
  const { open, finished, guideline } = burndown(report, by)
  return [
    { name: t('report.openWork'), values: open, look: 'main' },
    { name: t('report.finishedWork'), values: finished, look: 'done' },
    ...(guideline ? [{ name: t('report.guideline'), values: guideline, look: 'guide' as const }] : []),
  ]
})
/** The newest numbers. */
const latest = computed(() => report.days.findLast((d) => d.progress)?.progress)
const empty = computed(() => emptySprint(report))
const write = (work: Work) => by === 'issues' ? n(work.issues)
  : show(work.estimate ?? '0') + (work.missing ? ` (${t('estimate.missing', { count: work.missing })})` : '')

/** Says from when the report counts, if the dates of the sprint would mislead. */
const began = computed(() => {
  const { start, recorded, sprint } = report
  if (!start) return ''
  if (!recorded) return t('report.fromDate')
  return toDay(start) === toDay(sprint.startDate) ? '' : t('report.fromStart', { date: formatDay(start) })
})
</script>

<template>
  <p v-if="began" class="mb-3 max-w-prose">{{ began }}</p>
  <EmptyState v-if="report.noBurndown" :title="t(report.noBurndown === 'notStarted' ? 'report.notStarted' : 'report.noBurndown')"
    :text="t({ notStarted: 'report.notStartedText', unknown: 'report.unknown', tooLong: 'report.tooLong' }[report.noBurndown])" />
  <EmptyState v-else-if="empty" quiet :title="t('sprint.empty')" />
  <section v-else class="min-w-0">
    <h2 v-if="!compact" class="mb-3 text-lg">{{ t('report.burndown') }}</h2>
    <FormRow v-if="report.field && !compact" class="max-w-md">
      <FormField :label="t('report.by')"><SelectInput :model-value="by" :options="choices" @update:model-value="emit('choose', $event)" /></FormField>
    </FormRow>
    <p v-if="latest" class="mb-3 wrap-anywhere">{{ t('report.latest', { open: write(latest.open), finished: write(latest.finished) }) }}</p>
    <SeriesChart :title="t('report.burndown')" :axis="t('report.day')" :labels="labels" :series="series" />
    <p v-if="report.plannedDay" class="mt-3 max-w-prose text-muted">{{ t('report.guidelineAbout') }}</p>
  </section>
</template>
