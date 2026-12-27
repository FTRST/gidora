<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BurndownChart from '../boards/BurndownChart.vue'
import FilterReport from '../boards/FilterReport.vue'
import StatusReport from '../boards/StatusReport.vue'
import VelocityReport from '../boards/VelocityReport.vue'
import type { Report } from './reports'

const { report, heading } = defineProps<{ report: Report; heading: string }>()
const { t, n } = useI18n()
const config = computed(() => report.config)
const to = computed(() => {
  const { filterId, days, per, status, by } = config.value
  if (report.kind === 'progress') return { path: `/filters/${filterId}/report`, query: { days, per } }
  const project = `/projects/${report.project}`
  if (report.kind === 'burndown') return { path: `${project}/sprints/${report.data.sprint.id}`, query: { by } }
  return { path: `${project}/reports`, query: report.kind === 'velocity' ? { by } : { days, status: status || undefined } }
})
</script>

<template>
  <p class="font-bold">
    <bdi v-if="report.kind === 'progress'">{{ report.data.name }}</bdi>
    <template v-else>
      <bdi>{{ report.project }}</bdi>
      <template v-if="report.kind === 'burndown'"> · <bdi>{{ report.data.sprint.name }}</bdi></template>
    </template>
  </p>
  <p class="mb-3 text-sm text-muted">
    <template v-if="report.kind === 'progress' || report.kind === 'history'">{{ t('progress.lastDays', { count: n(config.days) }, config.days) }}</template>
    <template v-else>{{ t(report.data.field && config.by === 'estimates' ? 'estimate.title' : 'roles.issues') }}</template>
    <template v-if="report.kind === 'progress'"> · {{ t(config.per === 'week' ? 'progress.week' : 'report.day') }}</template>
  </p>
  <FilterReport v-if="report.kind === 'progress'" :filter="Number(config.filterId)" :days="config.days" :per="config.per" :supplied="report.data" />
  <StatusReport v-else-if="report.kind === 'history'" :project="report.project" :days="config.days" :status="config.status" :supplied="report.data" />
  <VelocityReport v-else-if="report.kind === 'velocity'" :project="report.project" :by="config.by" :supplied="report.data" />
  <template v-else>
    <p v-if="report.data.guessed">{{ t('report.imported') }}</p>
    <BurndownChart compact :report="report.data" :by="report.data.field ? config.by : 'issues'" />
  </template>
  <p class="mt-3 text-sm text-muted">{{ t('report.about') }}</p>
  <RouterLink :to="to" :aria-describedby="heading" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('dashboard.fullReport') }}</RouterLink>
</template>
