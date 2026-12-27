<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { isolate } from '../permissions/schemes'
import { useChoices, type Option } from '../issues/choices'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormRow from '../ui/FormRow.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import { failure, fields, valid } from './fields'

type Screen = Schemas['IssueScreen']
type Row = Schemas['IssueScreenField']
const path = '/rest/gidora/1/screens'
const { t } = useI18n()
const { projects, option } = useChoices()
const data = ref<Schemas['ScreenCatalogue']>()
const failed = ref(false)
const names = ref<Record<string, string>>({})
const projectList = ref<Option[]>([])
const types = ref<Option[]>([])
const builtins = ['description', 'assignee', 'priority', 'labels', 'components', 'versions', 'fixVersions', 'duedate', 'reporter', 'timetracking']
/** Fields that only moves ask for. */
const forMoves: Record<string, { label: string; hint: string }> = {
  comment: { label: 'comment.text', hint: 'screens.comment' },
  resolution: { label: 'results.resolution', hint: 'screens.resolution' },
}
const label = (key: string) => names.value[key] ?? t(forMoves[key]?.label ?? (key === 'duedate' ? 'issue.dueDate' : 'issue.' + key))
async function load() {
  failed.value = false
  try {
    const [result, custom, list, kinds] = await Promise.all([api.GET(path), fields(false), projects(), api.GET('/rest/api/3/issuetype')])
    if (!result.data || !list || !kinds.data) throw result.response
    types.value = kinds.data.map(v => option('type', v))
    names.value = Object.fromEntries(custom.map(f => [f.id, f.name]))
    projectList.value = list
    data.value = result.data
  } catch {
    data.value = undefined
    failed.value = true
  }
}
void load()

const open = ref(false)
const action = ref<'create' | 'update' | 'delete' | 'assign'>('create')
const id = ref('')
const name = ref('')
const tabs = ref<{ id: number; name: string }[]>([])
const tabChoices = computed(() => tabs.value.map(t => ({ value: String(t.id), label: t.name })))
const invalidTab = ref<number>()
let temporary = 0
function addTab() {
  tabs.value.push({ id: --temporary, name: '' })
  void nextTick(() => document.querySelector<HTMLElement>('#screen-tab-' + temporary + ' input')?.focus())
}
function changeTab(index: number, by: number) {
  const tab = tabs.value.splice(index, 1)[0]!
  if (by) tabs.value.splice(index + by, 0, tab)
  else for (const f of rows.value) if (f.tabId === String(tab.id)) f.tabId = String(tabs.value[0]!.id)
  const target = by ? tab : tabs.value[0]!
  void nextTick(() => document.querySelector<HTMLElement>('#screen-tab-' + target.id + ' input')?.focus())
}
const rows = ref<Row[]>([])
const project = ref('')
const scope = ref('')
const together = ref(false)
const operations = { create: 'screens.onCreate', edit: 'screens.onEdit', view: 'screens.page' }
const overrides = ref({ create: '', edit: '', view: '' })
const error = ref('')
const nameError = ref('')
const workflows = ref('')
const busy = ref(false)
const snapshot = () => JSON.stringify([id.value, name.value, rows.value, tabs.value, overrides.value, together.value])
const initial = ref('')
const dirty = computed(() => snapshot() !== initial.value)
const title = computed(() => 'screens.' + action.value)
const uses = (a: Schemas['ScreenAssignment'], screen: string) => [a.id, a.create, a.edit, a.view].includes(screen)
const used = (s: Screen) => data.value?.assignments.some(a => uses(a, s.id))
const assignments = computed(() => data.value?.assignments.filter(a => a.projectId === project.value) ?? [])
const shared = computed(() => projectList.value.filter(p => {
  const projectChoices = data.value?.assignments.filter(a => a.projectId === p.value) ?? []
  if (action.value === 'assign') return projectChoices.some(a => a.schemeId && a.schemeId === assignments.value[0]?.schemeId)
  return projectChoices.some(a => uses(a, id.value)) || (id.value === '1' && !projectChoices.some(a => !a.issueTypeId))
}))
function effective(type: string, operation: 'create' | 'edit' | 'view') {
  const a = assignments.value.find(v => v.issueTypeId === type) ?? assignments.value.find(v => !v.issueTypeId)
  return data.value?.screens.find(s => s.id === (a?.[operation] ?? a?.id ?? '1'))?.name
}
const choices = computed(() => [{ value: '', label: t('screens.inherit') },
  ...(data.value?.screens ?? []).map(s => ({ value: s.id, label: s.name }))])

function assigned() {
  const choice = assignments.value.find(a => a.issueTypeId === scope.value)
  id.value = choice?.id ?? ''
  together.value = false
  overrides.value = { create: choice?.create ?? '', edit: choice?.edit ?? '', view: choice?.view ?? '' }
  initial.value = snapshot()
}
function start(mode: typeof action.value, source?: Screen) {
  action.value = mode
  error.value = nameError.value = workflows.value = ''
  id.value = mode === 'create' ? '' : source?.id ?? ''
  name.value = mode === 'create' ? '' : source?.name ?? ''
  rows.value = source?.fields.map(f => ({ ...f })) ?? []
  for (const key of [...builtins, ...Object.keys(forMoves), ...Object.keys(names.value)]) {
    if (!rows.value.some(f => f.key === key)) rows.value.push({ key, create: false, edit: false, page: false, required: false })
  }
  invalidTab.value = undefined
  const originals = source?.tabs ?? [{ id: -1, name: t('screens.main') }]
  tabs.value = originals.map(tab => ({ name: tab.name, id: mode === 'create' ? --temporary : tab.id! }))
  for (const f of rows.value) {
    const index = originals.findIndex(tab => String(tab.id) === f.tabId)
    f.tabId = String(tabs.value[Math.max(index, 0)]!.id)
  }
  project.value = projectList.value[0]?.value ?? ''
  scope.value = ''
  if (mode === 'assign') assigned()
  else initial.value = snapshot()
  open.value = true
}

async function move(index: number, by: number) {
  const to = index + by
  rows.value.splice(to, 0, ...rows.value.splice(index, 1))
  await nextTick()
  const row = document.querySelectorAll('#screen-form li')[to]
  const buttons = row?.querySelectorAll('button')
  const target = buttons?.[by === 1 ? 1 : 0]
  if (target && !target.disabled) target.focus()
  else row?.querySelector<HTMLButtonElement>('button:enabled')?.focus()
}

async function save() {
  if (busy.value || !data.value) return
  error.value = nameError.value = workflows.value = ''
  const body: Schemas['ScreenChange'] = { version: data.value.version, action: action.value, id: id.value }
  if (action.value === 'assign') {
    body.projectId = project.value
    body.issueTypeId = scope.value
    if (id.value) body.overrides = overrides.value
    body.shared = together.value
  } else if (action.value !== 'delete') {
    if (!valid(name.value) || data.value.screens.some(s => s.id !== id.value && s.name.toLowerCase() === name.value.trim().toLowerCase())) {
      nameError.value = t('screens.invalid')
      return focusError('#screen-form')
    }
    invalidTab.value = tabs.value.find((tab, i) => !valid(tab.name) ||
      tabs.value.slice(0, i).some(t => t.name.trim().toLowerCase() === tab.name.trim().toLowerCase()))?.id
    if (invalidTab.value != null) return focusError('#screen-form')
    body.tabs = tabs.value
    body.name = name.value
    body.fields = rows.value.filter(f => f.create || f.edit || f.page || f.required)
  }
  busy.value = true
  try {
    const { response, error: refused } = await api.POST(path, { body })
    if (!response.ok) {
      if ((refused as { errors?: Record<string, string> } | undefined)?.errors?.name) {
        nameError.value = t('screens.invalid')
        return focusError('#screen-form')
      }
      const message = (refused as Schemas['ErrorCollection'] | undefined)?.errorMessages?.[0]
      workflows.value = message?.match(/^First remove the screen from these (?:workflows|schemes): (.*)\.$/s)?.[1] ?? ''
      error.value = t(workflows.value ? message?.includes('these schemes:') ? 'screens.inScheme' : 'screens.inWorkflow' : failure(response.status))
      return
    }
    open.value = false
    await load()
    void catchFocus(() => document.querySelector('main h1'))
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <PageHeader :title="t('screens.title')">
    <AppButton v-if="data" variant="primary" @click="start('create')">{{ t('screens.create') }}</AppButton>
    <AppButton v-if="projectList.length && data" @click="start('assign')">{{ t('screens.assign') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!data" />
  <template v-else>
    <p class="mb-4 max-w-prose">{{ t('screens.warning') }}</p>
    <p v-if="!projectList.length" class="mb-4">{{ t('issue.noProjectsAdmin') }}</p>
    <ul>
      <li v-for="s in data.screens" :key="s.id" class="flex flex-wrap items-center gap-2 border-t py-3">
        <p :id="'screen-' + s.id" class="min-w-0 grow wrap-anywhere"><bdi>{{ s.name }}</bdi>
          <span v-if="s.id === '1'" class="ms-2 text-muted">{{ t('screens.default') }}</span>
          <span v-else-if="used(s)" class="ms-2 text-muted">{{ t('screens.used') }}</span>
        </p>
        <AppButton :aria-describedby="'screen-' + s.id" @click="start('update', s)">{{ t('screens.update') }}</AppButton>
        <AppButton :aria-describedby="'screen-' + s.id" @click="start('create', s)">{{ t('action.duplicate') }}</AppButton>
        <AppButton v-if="s.id !== '1' && !used(s)" :aria-describedby="'screen-' + s.id" @click="start('delete', s)">{{ t('action.delete') }}</AppButton>
      </li>
    </ul>
    <AppDialog v-model:open="open" wide :title="t(title)" :dirty="dirty">
      <form v-if="open" id="screen-form" @submit.prevent="save">
        <p v-if="shared.length && (action === 'update' || action === 'assign')" class="mb-4 wrap-anywhere">
          <strong class="block">{{ t('screens.projects') }}</strong> <bdi v-for="p in shared" :key="p.value" class="me-2">{{ p.label }}</bdi>
        </p>
        <p v-if="action === 'delete'" class="wrap-anywhere"><bdi>{{ name }}</bdi></p>
        <template v-else-if="action === 'assign'">
          <FormField :label="t('issue.project')"><SearchInput :disabled="dirty" :model-value="project" :options="projectList" @update:model-value="project = $event; assigned()" /></FormField>
          <table class="mb-4 w-full table-fixed wrap-anywhere text-start">
            <thead><tr><th v-for="key in ['issue.type', 'screens.onCreate', 'screens.onEdit', 'screens.page']" :key="key" class="text-start">{{ t(key) }}</th></tr></thead>
            <tbody><tr v-for="type in types" :key="type.value" class="border-t">
              <th class="text-start"><bdi>{{ type.label }}</bdi></th>
              <td v-for="op in (['create', 'edit', 'view'] as const)" :key="op"><bdi>{{ effective(type.value, op) }}</bdi></td>
            </tr></tbody>
          </table>
          <CheckBox v-if="shared.length > 1" v-model="together" :label="t('screens.together')" :hint="t('screens.private')" />
          <FormField :label="t('issue.type')"><SelectInput :disabled="dirty" :model-value="scope" :options="[{ value: '', label: t('screens.all') }, ...types]" @update:model-value="scope = $event; assigned()" /></FormField>
          <FormField :label="t('screens.screen')" :hint="t('screens.fallback')"><SearchInput v-model="id" :options="choices" /></FormField>
          <template v-if="id">
            <FormField v-for="(key, op) in operations" :key="op" :label="t(key)"><SearchInput v-model="overrides[op]" :options="choices" /></FormField>
          </template>
        </template>
        <template v-else>
          <FormField :label="t('project.name')" :error="nameError"><TextInput v-model="name" dir="auto" /></FormField>
          <p class="mb-4">{{ t('screens.fixed') }}</p>
          <FormRow v-for="(tab, i) in tabs" :id="'screen-tab-' + tab.id" :key="tab.id">
            <FormField :label="t('screens.tabName')" :error="invalidTab === tab.id ? t('screens.invalid') : ''"><TextInput v-model="tab.name" dir="auto" /></FormField>
            <FormActions v-if="tabs.length > 1">
              <AppButton :disabled="!i" :aria-label="t('screens.up', { name: isolate(tab.name) })" @click="changeTab(i, -1)">{{ t('fields.up') }}</AppButton>
              <AppButton :disabled="i === tabs.length - 1" :aria-label="t('screens.down', { name: isolate(tab.name) })" @click="changeTab(i, 1)">{{ t('fields.down') }}</AppButton>
              <AppButton :aria-label="t('action.deleteNamed', { name: isolate(tab.name) })" @click="changeTab(i, 0)">{{ t('action.delete') }}</AppButton>
            </FormActions>
          </FormRow>
          <AppButton class="mb-4" @click="addTab">{{ t('screens.addTab') }}</AppButton>
          <ol>
            <li v-for="(f, index) in rows" :key="f.key" class="border-t py-3">
              <h2 :id="'row-' + f.key" class="wrap-anywhere"><bdi>{{ label(f.key) }}</bdi> <bdi v-if="names[f.key]" class="text-sm text-muted">{{ f.key }}</bdi></h2>
              <FormField v-if="tabs.length > 1" :label="t('screens.tab') + ' · ' + isolate(label(f.key))"><SelectInput v-model="f.tabId" :options="tabChoices" /></FormField>
              <div class="grid grid-cols-1 gap-x-3 sm:grid-cols-2" role="group" :aria-labelledby="'row-' + f.key">
                <CheckBox v-if="forMoves[f.key]" v-model="f.edit" :label="t('screens.inMoves')" />
                <template v-else>
                  <CheckBox v-model="f.create" :label="t('screens.onCreate')" />
                  <CheckBox v-model="f.edit" :label="t('screens.onEdit')" />
                  <CheckBox v-model="f.page" :label="t('screens.page')" />
                </template>
                <CheckBox v-model="f.required" :label="t('screens.required')" />
              </div>
              <p v-if="forMoves[f.key]" class="mb-2 text-sm text-muted">{{ t(forMoves[f.key]!.hint) }}</p>
              <div class="flex flex-wrap gap-2">
                <AppButton :aria-describedby="'row-' + f.key" :disabled="index === 0" @click="move(index, -1)">{{ t('fields.up') }}</AppButton>
                <AppButton :aria-describedby="'row-' + f.key" :disabled="index === rows.length - 1" @click="move(index, 1)">{{ t('fields.down') }}</AppButton>
              </div>
            </li>
          </ol>
        </template>
      </form>
      <template #footer="{ close }">
        <p role="alert" class="min-w-0 grow wrap-anywhere text-accent">{{ error }} <bdi>{{ workflows }}</bdi></p>
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton form="screen-form" type="submit" :variant="action === 'delete' ? 'danger' : 'primary'">{{ t(action === 'delete' ? 'action.delete' : 'action.save') }}</AppButton>
      </template>
    </AppDialog>
  </template>
</template>
