<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import SeriesChart, { type Series } from '../ui/SeriesChart.vue'
import type { Count, Work } from './burndown'
import { useEstimates } from './estimates'
import { known, velocity, type Velocity, useReport } from './progress'

// What was planned and finished in the last closed sprints of a project. It knows nothing of
// the page around it, so that it can be anywhere.
const { project, supplied } = defineProps<{ project: string; supplied?: Velocity }>()
const chosen = defineModel<Count>('by', { required: true })
const { t, n } = useI18n()
const { show } = useEstimates()
const { report, status, retry } = useReport([() => project], (signal) => velocity(project, signal), () => supplied)

const by = computed<Count>(() => report.value?.field ? chosen.value : 'issues')
const choices = computed(() => [{ value: 'estimates', label: t('estimate.title') }, { value: 'issues', label: t('roles.issues') }])
const sprints = computed(() => report.value?.sprints ?? [])
const cut = (name: string) => [...name].length > 12 ? `${[...name].slice(0, 11).join('')}…` : name
const labels = computed(() => sprints.value.map(({ sprint }) => ({ short: cut(sprint.name), long: isolate(sprint.name) })))
const series = computed<Series[]>(() => [
  { name: t('progress.planned'), values: sprints.value.map((s) => known(s.planned, by.value)), look: 'main' },
  { name: t('report.finishedWork'), values: sprints.value.map((s) => known(s.finished, by.value)), look: 'done' },
])
const write = (work: Work | undefined) => !work ? t('progress.notKnown') : by.value === 'issues' ? n(work.issues)
  : show(work.estimate ?? '0') + (work.missing ? ` (${t('estimate.missing', { count: work.missing })})` : '')
</script>

<template>
  <section class="min-w-0">
    <h2 v-if="!supplied" class="mb-3 text-lg">{{ t('progress.velocity') }}</h2>
    <p v-if="!supplied" class="mb-3 max-w-prose">{{ t('progress.velocityAbout') }}</p>
    <LoadingSpinner v-if="status === 'loading'" />
    <EmptyState v-else-if="status === 'missing'" :title="t('project.notFound')" :text="t('project.notFoundText')" />
    <EmptyState v-else-if="status !== 'ready' || !report" :title="t('error.title')" :text="t('error.text')">
      <AppButton @click="retry++">{{ t('error.retry') }}</AppButton>
    </EmptyState>
    <EmptyState v-else-if="!sprints.length" quiet :title="t('sprint.closedNone')" />
    <template v-else>
      <p v-if="report.guessed" class="mb-3 max-w-prose">{{ t('report.imported') }}</p>
      <FormRow v-if="report.field && !supplied" class="max-w-md">
        <FormField :label="t('report.by')"><SelectInput :model-value="by" :options="choices" @update:model-value="chosen = $event as Count" /></FormField>
      </FormRow>
      <SeriesChart bars :title="t('progress.velocity')" :axis="t('sprint.title')" :labels="labels" :series="series" />
      <ul v-if="!supplied" class="mt-3 max-w-3xl divide-y divide-hair border-y border-hair wrap-anywhere">
        <li v-for="{ sprint, planned, finished } in sprints" :key="sprint.id" class="py-2">
          <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project}/sprints/${sprint.id}`"><bdi class="min-w-0">{{ sprint.name }}</bdi></RouterLink>
          <p>{{ t('progress.sprint', { planned: write(planned), finished: write(finished) }) }}</p>
        </li>
      </ul>
    </template>
  </section>
</template>
