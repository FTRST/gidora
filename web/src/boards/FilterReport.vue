<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { useDates } from '../app/dates'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import SeriesChart, { type Series } from '../ui/SeriesChart.vue'
import { period, useReport, weeks, type Per } from './progress'
import { usePeriods } from './periods'

// How many of the issues that a saved filter finds were created and finished over time. It
// knows nothing of the page around it, so that it can be anywhere.
const { filter } = defineProps<{ filter: number }>()
const days = defineModel<number>('days', { required: true })
const per = defineModel<Per>('per', { required: true })
const emit = defineEmits<{ named: [name: string] }>()
const { t, n } = useI18n()
const { formatDate, formatShort } = useDates()
const periods = usePeriods()
const { report, status, retry } = useReport([() => filter, days, per], (signal) =>
  api.GET('/rest/gidora/1/filter/{id}/progress', { signal, params: { path: { id: filter }, query: period(days.value, per.value) } }))
watch(report, (r) => emit('named', r?.name ?? ''))

const steps = computed(() => [{ value: 'week', label: t('progress.week') }, { value: 'day', label: t('report.day') }])
const rows = computed(() => per.value === 'week' ? weeks(report.value?.days ?? []) : report.value?.days ?? [])
const labels = computed(() => rows.value.map(({ day }) => ({
  short: formatShort(day), long: per.value === 'week' ? t('progress.weekFrom', { date: formatDate(day) }) : formatDate(day),
})))
const series = computed<Series[]>(() => [
  { name: t('progress.created'), values: rows.value.map((r) => r.created), look: 'main' },
  { name: t('progress.finished'), values: rows.value.map((r) => r.finished), look: 'done' },
])
const sum = (what: 'created' | 'finished') => n(rows.value.reduce((all, r) => all + r[what], 0))
</script>

<template>
  <section class="min-w-0">
    <EmptyState v-if="status === 'missing'" :title="t('filter.missing')" />
    <EmptyState v-else-if="status === 'refused'" :title="t('filter.hidden')" :text="t('filter.hiddenText')" />
    <template v-else>
      <h2 v-if="report" class="mb-3 text-lg tracking-normal normal-case"><bdi>{{ report.name }}</bdi></h2>
      <FormRow class="max-w-2xl">
        <FormField :label="t('progress.period')"><SelectInput :model-value="String(days)" :options="periods" @update:model-value="days = Number($event)" /></FormField>
        <FormField :label="t('progress.per')"><SelectInput :model-value="per" :options="steps" @update:model-value="per = $event as Per" /></FormField>
      </FormRow>
      <LoadingSpinner v-if="status === 'loading'" />
      <EmptyState v-else-if="status !== 'ready' || !report" :title="t(status === 'slow' ? 'progress.slow' : 'error.title')" :text="t(status === 'slow' ? 'progress.slowFilter' : 'error.text')">
        <AppButton @click="retry++">{{ t('error.retry') }}</AppButton>
      </EmptyState>
      <template v-else>
        <p v-if="report.guessed" class="mb-3 max-w-prose">{{ t('report.imported') }}</p>
        <p class="mb-3">{{ t('progress.sum', { created: sum('created'), finished: sum('finished') }) }}</p>
        <!-- More bars than this would be too thin on a phone. -->
        <SeriesChart :bars="rows.length <= 16" :title="t('progress.createdAndFinished')" :axis="t(per === 'week' ? 'progress.week' : 'report.day')" :labels="labels" :series="series" />
      </template>
    </template>
  </section>
</template>
