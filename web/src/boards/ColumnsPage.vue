<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useNames } from '../issues/names'
import { usePermissions } from '../projects/permissions'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TabPanel from '../ui/TabPanel.vue'
import TextInput from '../ui/TextInput.vue'

const path = '/rest/gidora/1/project/{projectIdOrKey}/board-columns'
const most = 50
const { t, n } = useI18n()
const display = useNames()
const route = useRoute()
const project = computed(() => String(route.params.key))
// Without an ID, this is about the first board of the project.
const board = computed(() => route.query.board ? Number(route.query.board) : undefined)
const boardName = ref('')
const inPath = computed(() => ({ path: { projectIdOrKey: project.value }, query: board.value === undefined ? {} : { boardId: board.value } }))
const { can, failed: permissionsFailed, missing, pending, loadPermissions } = usePermissions('projectKey', () => project.value)

/** What the server has. The rest is what the dialog changes. */
const saved = ref<Schemas['BoardColumns']>()
const open = ref(false)
const tab = ref('')
type Draft = { key: string; name: string; min?: number; max?: number }
const columns = ref<Draft[]>([])
/** The column of each status, or '' for none. */
const places = ref<Record<string, string>>({})
const statuses = computed(() => saved.value?.statuses ?? [])
const original = ref('')
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const busy = ref(false)
const tried = ref(false)
const message = ref('')
const error = ref('')
const conflict = computed(() => error.value === 'columns.conflict')
const reloadButton = useTemplateRef('reloadButton')
let made = 0

const body = computed(() => columns.value.map((c) => ({
  name: c.name.trim(), min: c.min, max: c.max, statuses: statuses.value.map((s) => s.id!).filter((id) => places.value[id] === c.key),
})))
const dirty = computed(() => JSON.stringify(body.value) !== original.value)
const left = computed(() => statuses.value.filter((s) => !places.value[s.id!]))
const homeless = computed(() => statuses.value.filter((s) => !saved.value?.columns.some((c) => c.statuses.includes(s.id!))))
const statusNames = (ids: string[]) => statuses.value.filter((s) => ids.includes(s.id!))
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

const limits = ({ min, max }: { min?: number; max?: number }) => [
  min !== undefined && t('board.minimum', { min: n(min) }), max !== undefined && t('board.maximum', { max: n(max) }),
].filter(Boolean).join(' · ')
const wrong = (column: Draft) => !!(problem(column) || limitError(column, 'min') || limitError(column, 'max'))
const tabs = computed(() => [
  { key: 'columns', label: t('results.columns'), error: tried.value && columns.value.some(wrong) },
  { key: 'statuses', label: t('columns.statuses') },
])

/** Without `quiet` the page shows that it's loading, and the dialog closes. */
async function load(quiet = false) {
  if (!quiet) {
    status.value = 'loading'
    open.value = false
  }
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
      open.value = false
      status.value = response.status === 404 ? 'missing' : 'failed'
      return
    }
    saved.value = data
    status.value = 'ready'
  } catch {
    if (wanted !== inPath.value) return
    open.value = false
    status.value = 'failed'
  }
}
watch(inPath, () => load(), { immediate: true })

/** Starts from what the server has. */
function fill() {
  const { columns: now } = saved.value!
  columns.value = now.map((c) => ({ key: String(++made), name: c.name, min: c.min, max: c.max }))
  places.value = Object.fromEntries(now.flatMap((c, i) => c.statuses.map((id) => [id, columns.value[i]!.key])))
  original.value = JSON.stringify(body.value)
  tried.value = false
  error.value = ''
}
function start() {
  if (busy.value) return
  fill()
  message.value = ''
  open.value = true
}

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
  await load(true)
  if (!open.value) return
  fill()
  tab.value = ''
  void catchFocus(() => document.querySelector('#board-columns input'))
}

async function save(reset = false) {
  if (busy.value || conflict.value) return
  error.value = ''
  tried.value = !reset
  if (!reset && columns.value.some(wrong)) return focusError('#board-columns')
  busy.value = true
  const { automatic, columns: seen } = saved.value!
  try {
    const { response } = await api.PUT(path, { params: inPath.value, body: { columns: reset ? [] : body.value, seen: { automatic, columns: seen } } })
    if (response.ok) {
      await load(true)
      open.value = false
      if (status.value === 'ready') message.value = 'columns.saved'
    } else if (response.status === 409) {
      error.value = 'columns.conflict'
      void catchFocus(() => reloadButton.value?.$el)
    } else error.value = response.status === 400 ? 'columns.stale' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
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
  <LoadingSpinner v-else-if="pending || !saved || status === 'loading'" />
  <p v-else-if="!can('ADMINISTER_PROJECTS')" class="max-w-prose">{{ t('columns.denied') }}</p>
  <div v-else class="max-w-3xl wrap-anywhere">
    <p v-if="boardName" class="mb-4 text-lg font-bold"><bdi>{{ boardName }}</bdi></p>
    <p class="mb-4 max-w-prose">{{ t(saved.automatic ? 'columns.automatic' : 'columns.about') }}</p>
    <AppButton @click="start">{{ t('columns.edit') }}</AppButton>
    <p role="status" class="my-4 font-bold">{{ message && t(message) }}</p>
    <ol class="divide-y divide-hair border-y border-hair">
      <li v-for="(column, i) in saved.columns" :key="i" class="py-3">
        <h2 dir="auto" class="text-lg tracking-normal normal-case">{{ display('status', column.name) }}</h2>
        <ul v-if="column.statuses.length" class="flex flex-wrap gap-x-4">
          <li v-for="s in statusNames(column.statuses)" :key="s.id"><bdi>{{ display('status', s.name) }}</bdi></li>
        </ul>
        <p v-else class="text-muted">{{ t('board.noStatus') }}</p>
        <p v-if="column.min !== undefined || column.max !== undefined" class="text-muted">{{ limits(column) }}</p>
      </li>
    </ol>
    <template v-if="homeless.length">
      <h2 class="mt-4 text-lg">{{ t('columns.none') }}</h2>
      <ul class="flex flex-wrap gap-x-4">
        <li v-for="s in homeless" :key="s.id"><bdi>{{ display('status', s.name) }}</bdi></li>
      </ul>
      <p>{{ t('columns.left') }}</p>
    </template>
    <AppDialog v-model:open="open" v-model:tab="tab" large :title="t('columns.edit')" :tabs="tabs" :dirty="dirty">
      <form v-if="open" id="board-columns" class="wrap-anywhere" novalidate @submit.prevent="save()">
        <TabPanel tab="columns">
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
                <AppButton v-if="i" :aria-label="t('columns.moveUp', { number: i + 1 })" @click="reorder(i, -1)">{{ t('workflow.up') }}</AppButton>
                <AppButton v-if="i + 1 < columns.length" :aria-label="t('columns.moveDown', { number: i + 1 })" @click="reorder(i, 1)">{{ t('workflow.down') }}</AppButton>
                <AppButton v-if="columns.length > 1" :aria-label="t('columns.removeNamed', { number: i + 1 })" @click="remove(i)">{{ t('columns.remove') }}</AppButton>
              </div>
            </li>
          </ol>
          <AppButton v-if="columns.length < most" class="mt-4" @click="add">{{ t('columns.add') }}</AppButton>
        </TabPanel>
        <TabPanel tab="statuses">
          <FormField v-for="s in statuses" :key="s.id" dir="auto" :label="display('status', s.name)">
            <SelectInput v-model="places[s.id!]" dir="auto" :options="options" />
          </FormField>
        </TabPanel>
        <p role="status" class="mt-4 font-bold">{{ left.length ? t('columns.left') : '' }}</p>
        <p role="alert" class="mt-2 font-bold text-accent">{{ error && t(error) }}</p>
        <AppButton v-if="conflict" ref="reloadButton" class="mt-2" @click="reload">{{ t('workflow.reload') }}</AppButton>
      </form>
      <template #footer="{ close }">
        <AppButton v-if="!saved.automatic && !conflict" @click="save(true)">{{ t('columns.reset') }}</AppButton>
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton v-if="!conflict" type="submit" form="board-columns" variant="primary" :aria-busy="busy">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </div>
</template>
