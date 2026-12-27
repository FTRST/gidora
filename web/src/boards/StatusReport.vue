<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { useDates } from '../app/dates'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import SeriesChart, { type Series } from '../ui/SeriesChart.vue'
import { period, statusKey, useReport } from './progress'
import { usePeriods } from './periods'

// How many issues of a project were in each status on each day. It knows nothing of the
// page around it, so that it can be anywhere.
const { project } = defineProps<{ project: string }>()
const days = defineModel<number>('days', { required: true })
/** The status to show, or nothing for the categories. */
const shown = defineModel<string>('status', { required: true })
const { t, n } = useI18n()
const name = useNames()
const { formatDate, formatShort } = useDates()
const periods = usePeriods()
const { report, status, retry } = useReport([() => project, days], (signal) =>
  api.GET('/rest/gidora/1/project/{projectIdOrKey}/status-history', { signal, params: { path: { projectIdOrKey: project }, query: period(days.value) } }))

const one = computed(() => report.value?.statuses.find((s) => statusKey(s) === shown.value))
const choices = computed(() => [{ value: '', label: t('progress.categories') }, ...(report.value?.statuses ?? []).map((s) => ({ value: statusKey(s), label: name('status', s.name) }))])
const labels = computed(() => (report.value?.days ?? []).map((day) => ({ short: formatShort(day), long: formatDate(day) })))
const looks = {
  new: { name: 'name.toDo', look: 'main' }, indeterminate: { name: 'name.inProgress', look: 'middle' },
  done: { name: 'name.done', look: 'done' }, unknown: { name: 'progress.unknown', look: 'guide' },
} as const
const series = computed<Series[]>(() => one.value
  ? [{ name: name('status', one.value.name), values: one.value.counts, look: 'main' }]
  : (report.value?.categories ?? []).map(({ category, counts }) => ({ name: t(looks[category].name), values: counts, look: looks[category].look })))
</script>

<template>
  <section class="min-w-0">
    <h2 class="mb-3 text-lg">{{ t('progress.statuses') }}</h2>
    <p class="mb-3 max-w-prose">{{ t('progress.statusesAbout') }}</p>
    <EmptyState v-if="status === 'missing'" :title="t('project.notFound')" :text="t('project.notFoundText')" />
    <template v-else>
      <FormRow class="max-w-2xl">
        <FormField :label="t('progress.period')"><SelectInput :model-value="String(days)" :options="periods" @update:model-value="days = Number($event)" /></FormField>
        <FormField :label="t('progress.show')"><SelectInput dir="auto" :model-value="one ? shown : ''" :options="choices" @update:model-value="shown = $event" /></FormField>
      </FormRow>
      <LoadingSpinner v-if="status === 'loading'" />
      <EmptyState v-else-if="status !== 'ready' || !report" :title="t(status === 'slow' ? 'progress.slow' : 'error.title')" :text="t(status === 'slow' ? 'progress.slowText' : 'error.text')">
        <AppButton @click="retry++">{{ t('error.retry') }}</AppButton>
      </EmptyState>
      <EmptyState v-else-if="!report.statuses.length" quiet :title="t('progress.empty')" />
      <template v-else>
        <p v-if="report.guessed" class="mb-3 max-w-prose">{{ t('report.imported') }}</p>
        <SeriesChart :title="t('progress.statuses')" :axis="t('report.day')" :labels="labels" :series="series" />
        <table class="mt-6 w-full max-w-3xl table-fixed text-start wrap-anywhere">
          <caption class="mb-2 text-start">{{ t('progress.compare') }}</caption>
          <thead>
            <tr class="border-b-2 border-rule">
              <th scope="col" class="py-2 pe-2 text-start">{{ t('issue.status') }}</th>
              <th scope="col" class="py-2 ps-2 text-end">{{ labels[0]!.long }}</th>
              <th scope="col" class="py-2 ps-2 text-end">{{ labels.at(-1)!.long }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="s in report.statuses" :key="statusKey(s)" class="border-b border-hair">
              <th scope="row" class="py-2 pe-2 text-start font-normal"><bdi>{{ name('status', s.name) }}</bdi></th>
              <td class="py-2 ps-2 text-end">{{ n(s.counts[0]!) }}</td>
              <td class="py-2 ps-2 text-end">{{ n(s.counts.at(-1)!) }}</td>
            </tr>
          </tbody>
        </table>
      </template>
    </template>
  </section>
</template>
