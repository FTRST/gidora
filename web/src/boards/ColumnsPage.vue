<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import { useNames } from '../issues/names'
import { usePermissions } from '../projects/permissions'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'

const path = '/rest/gidora/1/project/{projectIdOrKey}/board-columns'
const most = 50
const { t } = useI18n()
const display = useNames()
const route = useRoute()
const project = computed(() => String(route.params.key))
// Without an ID, this is about the first board of the project.
const board = computed(() => route.query.board ? Number(route.query.board) : undefined)
const boardName = ref('')
const inPath = computed(() => ({ path: { projectIdOrKey: project.value }, query: board.value === undefined ? {} : { boardId: board.value } }))
const { can, failed: permissionsFailed, missing, pending, loadPermissions } = usePermissions('projectKey', () => project.value)

type Draft = { key: string; name: string; min?: number; max?: number }
const columns = ref<Draft[]>([])
/** The column of each status, or '' for none. */
const places = ref<Record<string, string>>({})
const statuses = ref<Schemas['StatusDetails'][]>([])
const automatic = ref(false)
let seen: Schemas['BoardColumnsSeen'] | undefined
const original = ref('')
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const busy = ref(false)
const tried = ref(false)
const message = ref('')
const conflict = computed(() => message.value === 'columns.conflict')
const reloadButton = useTemplateRef('reloadButton')
let made = 0

const body = computed(() => columns.value.map((c) => ({
  name: c.name.trim(), min: c.min, max: c.max, statuses: statuses.value.map((s) => s.id!).filter((id) => places.value[id] === c.key),
})))
const dirty = computed(() => status.value === 'ready' && JSON.stringify(body.value) !== original.value)
useUnsaved(() => dirty.value)
const left = computed(() => statuses.value.filter((s) => !places.value[s.id!]))
const options = computed(() => [
  ...columns.value.map((c, i) => ({ value: c.key, label: display('status', c.name) || String(i + 1) })),
  { value: '', label: t('columns.none') },
])

function problem(column: Draft) {
  const name = column.name.trim().toLowerCase()
  if (!name || [...name].length > 60) return 'columns.nameWrong'
  return columns.value.some((c) => c !== column && c.name.trim().toLowerCase() === name) ? 'columns.nameTaken' : ''
}

function readLimit(event: Event) {
  const input = event.target as HTMLInputElement
  return input.value || input.validity.badInput ? input.valueAsNumber : undefined
}

function limitError(column: Draft, field: 'min' | 'max') {
  const value = column[field]
  if (value === undefined) return ''
  const least = field === 'min' ? 0 : 1
  if (!Number.isInteger(value) || value < least || value > 1000000) return t('columns.range', { least })
  if (field === 'max' && column.min !== undefined && value < column.min) return t('columns.reversed')
  return ''
}

async function load() {
  status.value = 'loading'
  message.value = ''
  const wanted = inPath.value
  try {
    const [{ data, response }, named] = await Promise.all([
      api.GET(path, { params: wanted }),
      board.value === undefined ? undefined : api.GET('/rest/agile/1.0/board/{boardId}', { params: { path: { boardId: board.value } } }),
    ])
    if (wanted !== inPath.value) return
    boardName.value = named?.data?.name ?? ''
    if (!data) {
      status.value = response.status === 404 ? 'missing' : 'failed'
      return
    }
    seen = { automatic: data.automatic, columns: data.columns }
    automatic.value = data.automatic
    statuses.value = data.statuses
    columns.value = data.columns.map((c) => ({ key: String(++made), name: c.name, min: c.min, max: c.max }))
    places.value = Object.fromEntries(data.columns.flatMap((c, i) => c.statuses.map((id) => [id, columns.value[i]!.key])))
    original.value = JSON.stringify(body.value)
    tried.value = false
    status.value = 'ready'
  } catch {
    if (wanted === inPath.value) status.value = 'failed'
  }
}
watch(inPath, load, { immediate: true })

const nameField = (key: string) => document.querySelector<HTMLElement>(`[data-column="${key}"] input`)
async function add() {
  const key = String(++made)
  columns.value.push({ key, name: '' })
  await nextTick()
  nameField(key)?.focus()
}

function reorder(index: number, step: number) {
  const [column] = columns.value.splice(index, 1)
  columns.value.splice(index + step, 0, column!)
  void catchFocus(() => nameField(column!.key))
}

function remove(index: number) {
  const [column] = columns.value.splice(index, 1)
  for (const id in places.value) if (places.value[id] === column!.key) places.value[id] = ''
  void catchFocus(() => nameField(columns.value[Math.min(index, columns.value.length - 1)]!.key))
}

async function reload() {
  await load()
  void catchFocus(() => document.querySelector('main h1'))
}

async function save(reset = false) {
  if (busy.value || conflict.value) return
  message.value = ''
  tried.value = !reset
  if (!reset && columns.value.some((c) => problem(c) || limitError(c, 'min') || limitError(c, 'max'))) return focusError('#board-columns')
  busy.value = true
  try {
    const { response } = await api.PUT(path, { params: inPath.value, body: { columns: reset ? [] : body.value, seen } })
    if (response.ok) {
      await load()
      message.value = 'columns.saved'
      void catchFocus(() => document.querySelector('main h1'))
    } else if (response.status === 409) {
      message.value = 'columns.conflict'
      void catchFocus(() => reloadButton.value?.$el)
    } else message.value = response.status === 400 ? 'columns.stale' : 'issue.saveFailed'
  } catch {
    message.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <PageHeader :title="t('columns.title')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/board', query: { project, board } }">{{ t('nav.board') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="status === 'missing' && board !== undefined && !missing" :title="t('boards.notFound')" :text="t('boards.notFoundText')" />
  <EmptyState v-else-if="status === 'missing' || missing" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <EmptyState v-else-if="status === 'failed' || permissionsFailed" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="load(); loadPermissions()">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <LoadingSpinner v-else-if="pending || !statuses.length && status === 'loading'" />
  <p v-else-if="!can('ADMINISTER_PROJECTS')" class="max-w-prose">{{ t('columns.denied') }}</p>
  <form v-else id="board-columns" class="max-w-3xl wrap-anywhere" novalidate @submit.prevent="save()">
    <p v-if="boardName" class="mb-4 text-lg font-bold"><bdi>{{ boardName }}</bdi></p>
    <p class="mb-4 max-w-prose">{{ t(automatic ? 'columns.automatic' : 'columns.about') }}</p>
    <p class="mb-4 max-w-prose">{{ t('columns.limits') }}</p>
    <ol class="divide-y divide-hair border-y border-hair">
      <li v-for="(column, i) in columns" :key="column.key" :data-column="column.key" class="py-3">
        <FormField :label="t('columns.name', { number: i + 1 })" :error="tried && problem(column) ? t(problem(column)) : ''">
          <TextInput v-model="column.name" dir="auto" autocomplete="off" />
        </FormField>
        <FormRow>
          <FormField :label="t('columns.minimum', { number: i + 1 })" :error="tried ? limitError(column, 'min') : ''">
            <TextInput type="number" min="0" max="1000000" :model-value="Number.isNaN(column.min) ? '' : column.min?.toString()" @input="column.min = readLimit($event)" />
          </FormField>
          <FormField :label="t('columns.maximum', { number: i + 1 })" :error="tried ? limitError(column, 'max') : ''">
            <TextInput type="number" min="1" max="1000000" :model-value="Number.isNaN(column.max) ? '' : column.max?.toString()" @input="column.max = readLimit($event)" />
          </FormField>
        </FormRow>
        <div class="flex flex-wrap gap-2">
          <AppButton v-if="i" :aria-label="`${t('workflow.up')}, ${t('columns.name', { number: i + 1 })}`" @click="reorder(i, -1)">{{ t('workflow.up') }}</AppButton>
          <AppButton v-if="i + 1 < columns.length" :aria-label="`${t('workflow.down')}, ${t('columns.name', { number: i + 1 })}`" @click="reorder(i, 1)">{{ t('workflow.down') }}</AppButton>
          <AppButton v-if="columns.length > 1" :aria-label="`${t('columns.remove')}, ${t('columns.name', { number: i + 1 })}`" @click="remove(i)">{{ t('columns.remove') }}</AppButton>
        </div>
      </li>
    </ol>
    <AppButton v-if="columns.length < most" class="my-4" @click="add">{{ t('columns.add') }}</AppButton>
    <h2 class="mb-3 text-lg">{{ t('columns.statuses') }}</h2>
    <FormField v-for="s in statuses" :key="s.id" dir="auto" :label="display('status', s.name)">
      <SelectInput v-model="places[s.id!]" dir="auto" :options="options" />
    </FormField>
    <p role="status" class="mb-3 font-bold">{{ left.length ? t('columns.left') : '' }}</p>
    <div v-if="!conflict" class="flex flex-wrap gap-2">
      <AppButton type="submit" variant="primary">{{ t('action.save') }}</AppButton>
      <AppButton v-if="!automatic" @click="save(true)">{{ t('columns.reset') }}</AppButton>
    </div>
    <p role="alert" class="mt-2">{{ message && t(message) }}</p>
    <AppButton v-if="conflict" ref="reloadButton" class="mt-2" @click="reload">{{ t('workflow.reload') }}</AppButton>
  </form>
</template>
