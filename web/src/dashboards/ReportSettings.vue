<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { listBoards, type Board } from '../boards/boards'
import { usePeriods } from '../boards/periods'
import { history, type StatusHistory } from '../boards/progress'
import type { Sprint } from '../boards/sprints'
import { useNames } from '../issues/names'
import { isolate } from '../permissions/schemes'
import { allPages } from '../search/pages'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import type { Config } from './settings'

const { module, error } = defineProps<{ module: string; error?: string }>()
const config = defineModel<Config>({ required: true })
const { t } = useI18n()
const name = useNames()
const periods = usePeriods()
const filter = computed(() => module === 'gidora:created-finished')
const statuses = computed(() => module === 'gidora:status-history')
const boards = shallowRef<Board[]>([])
const sprints = shallowRef<Sprint[]>([])
const lines = shallowRef<StatusHistory['statuses']>([])
const failed = ref(false)
const loading = ref(false)
const retry = ref(0)
const boardOptions = computed(() => [
  { value: '', label: t('dashboard.chooseBoard') },
  ...(config.value.boardId && !boards.value.some((b) => String(b.id) === config.value.boardId)
    ? [{ value: config.value.boardId, label: t('boards.notFound') }] : []),
  ...boards.value.map((b) => ({ value: String(b.id), label: `${isolate(b.name)} · ${isolate(b.key)}` })),
])
const sprintOptions = computed(() => [
  { value: 'active', label: t('dashboard.activeSprint') },
  { value: 'last', label: t('dashboard.lastSprint') },
  ...(Number(config.value.sprint) && !sprints.value.some((s) => String(s.id) === config.value.sprint)
    ? [{ value: config.value.sprint, label: t('report.notFound') }] : []),
  ...sprints.value.map((s) => ({ value: String(s.id), label: `${isolate(s.name)} · ${isolate(String(s.id))}` })),
])
const statusOptions = computed(() => [
  { value: '', label: t('progress.categories') },
  ...(config.value.status && !lines.value.some((s) => s.id === config.value.status)
    ? [{ value: config.value.status, label: t('dashboard.noIssues') }] : []),
  ...lines.value.flatMap((s) => s.id ? [{ value: s.id, label: name('status', s.name) }] : []),
])
function chooseBoard(boardId: string) {
  config.value = { ...config.value, boardId, status: '', sprint: 'active' }
}

watch([() => module, () => config.value.boardId, () => config.value.days, retry], async (_, __, cleanup) => {
  const controller = new AbortController()
  const { signal } = controller
  cleanup(() => controller.abort())
  failed.value = loading.value = false
  lines.value = []
  sprints.value = []
  if (filter.value) return
  loading.value = true
  try {
    if (!boards.value.length) {
      const list = await listBoards(signal)
      if (signal.aborted) return
      boards.value = list
    }
    const { boardId, days } = config.value
    const board = boards.value.find((b) => String(b.id) === boardId)
    if (!board) return
    if (statuses.value) {
      const { data } = await history(board.key, days, signal)
      if (!data) throw new Error()
      if (!signal.aborted) lines.value = data.statuses
    } else if (module === 'gidora:sprint-burndown') {
      const list = await allPages<Sprint>(async (startAt) => {
        const { data } = await api.GET('/rest/agile/1.0/board/{boardId}/sprint', {
          signal, params: { path: { boardId: board.id } }, querySerializer: () => `state=active,closed&maxResults=100&startAt=${startAt}`,
        })
        return { data: data as { values: Sprint[]; isLast: boolean } }
      })
      if (!signal.aborted) sprints.value = list
    }
  } catch {
    if (!signal.aborted) failed.value = true
  } finally {
    if (!signal.aborted) loading.value = false
  }
}, { immediate: true })
</script>

<template>
  <FormField v-if="!filter" :label="t('nav.board')" :hint="t('dashboard.wholeProject')" :error="error">
    <SelectInput dir="auto" :model-value="config.boardId" :options="boardOptions" @update:model-value="chooseBoard" />
  </FormField>
  <FormField v-if="module === 'gidora:sprint-burndown'" :label="t('sprint.title')">
    <SelectInput v-model="config.sprint" dir="auto" :options="sprintOptions" />
  </FormField>
  <FormField v-if="filter || statuses" :label="t('progress.period')">
    <SelectInput :model-value="String(config.days)" :options="periods" @update:model-value="config.days = Number($event)" />
  </FormField>
  <FormField v-if="filter" :label="t('progress.per')">
    <SelectInput :model-value="config.per" @update:model-value="config.per = $event === 'day' ? 'day' : 'week'" :options="[{ value: 'week', label: t('progress.week') }, { value: 'day', label: t('report.day') }]" />
  </FormField>
  <FormField v-else-if="statuses" :label="t('progress.show')">
    <SelectInput v-model="config.status" dir="auto" :options="statusOptions" />
  </FormField>
  <FormField v-else :label="t('report.by')">
    <SelectInput :model-value="config.by" @update:model-value="config.by = $event === 'issues' ? 'issues' : 'estimates'" :options="[{ value: 'estimates', label: t('estimate.title') }, { value: 'issues', label: t('roles.issues') }]" />
  </FormField>
  <p v-if="!filter && !boards.length && !failed && !loading">{{ t('project.noneMember') }}</p>
  <LoadingSpinner v-if="loading" />
  <p v-else-if="failed" role="alert">{{ t('error.title') }} <AppButton @click="retry++">{{ t('error.retry') }}</AppButton></p>
</template>
