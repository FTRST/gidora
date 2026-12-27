<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { allPages } from '../search/pages'
import { catalogue, isFixed, most } from '../search/columns'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import type { Gadget } from './arrange'
import { readSettings } from './content'
import { countable, readFields } from './fields'
import ReportSettings from './ReportSettings.vue'
import { modules, property, readConfig, sizes, tooLong, usualTitle, writeConfig, type Config } from './settings'

// Adds a gadget, or changes one.
const props = defineProps<{ dashboard: number; gadget?: Gadget }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [id: number, added: boolean] }>()
const { t, n } = useI18n()
const module = ref('')
const title = ref('')
const config = ref<Config>(readConfig(undefined))
const filters = shallowRef<{ value: string; label: string }[]>([])
const fields = shallowRef<Schemas['FieldDetails'][]>([])
const status = ref<'loading' | 'ready' | 'failed'>('loading')
const errors = ref<{ title?: string; board?: string; filter?: string; columns?: string; text?: string }>({})
const error = ref('')
const initial = ref('')
/** The new gadget, if only its settings are still missing. */
let made: number | undefined

const state = () => JSON.stringify([module.value, title.value, config.value])
const dirty = computed(() => status.value === 'ready' && state() !== initial.value)
const uses = (...keys: string[]) => keys.includes(module.value)
const withBoard = computed(() => uses('gidora:sprint-burndown', 'gidora:status-history', 'gidora:velocity'))
const needsFilter = computed(() => uses('gidora:filter-results', 'gidora:created-finished'))
const withFilter = computed(() => needsFilter.value || uses('gidora:field-counts'))
const withColumns = computed(() => uses('gidora:filter-results', 'gidora:my-issues'))
const filterOptions = computed(() => [
  ...(needsFilter.value ? [] : [{ value: '', label: t('dashboard.allIssues') }]),
  ...filters.value,
  // Saving something else must not lose the choice.
  ...(config.value.filterId && !filters.value.some((f) => f.value === config.value.filterId) ? [{ value: config.value.filterId, label: t('dashboard.unknownFilter') }] : []),
])
const all = computed(() => [...catalogue(fields.value, t).values()].filter((c) => !isFixed(c.id)))
const fieldOptions = computed(() => {
  const known = countable(fields.value, t)
  return known.some((f) => f.value === config.value.field) ? known : [{ value: config.value.field, label: t('dashboard.unknownField') }, ...known]
})
const sizeOptions = (now: number) => [...new Set([...sizes, now])].sort((a, b) => a - b).map((s) => ({ value: String(s), label: n(s) }))
const rows = computed({ get: () => String(config.value.rows), set: (v) => { config.value.rows = Number(v) } })
const values = computed({ get: () => String(config.value.values), set: (v) => { config.value.values = Number(v) } })
function toggle(id: string, on: boolean) {
  const { columns } = config.value
  config.value.columns = on ? [...columns, id] : columns.filter((x) => x !== id)
}

let latest = 0
async function load() {
  const mine = ++latest
  status.value = 'loading'
  try {
    const [found, known, settings] = await Promise.all([
      allPages((startAt) => api.GET('/rest/api/3/filter/search', { params: { query: { startAt, maxResults: 100 } } })),
      readFields(),
      props.gadget ? readSettings(props.dashboard, props.gadget.id) : readConfig(undefined),
    ])
    if (mine !== latest) return
    filters.value = found.map((f) => ({ value: f.id ?? '', label: f.name ?? '' }))
    fields.value = known
    // What was deleted can't be unchecked, so it must not count.
    const ids = new Set(all.value.map((c) => c.id))
    config.value = { ...settings, columns: settings.columns.filter((c) => ids.has(c)) }
    initial.value = state()
    status.value = 'ready'
  } catch {
    if (mine === latest) status.value = 'failed'
  }
}
watch(open, (now) => {
  if (!now) {
    latest++
    // It is there already, even without its settings.
    if (made !== undefined) emit('saved', made, true)
    made = undefined
    return
  }
  const { gadget } = props
  module.value = gadget?.moduleKey ?? modules[0]!.key
  title.value = gadget && !usualTitle(gadget.moduleKey, gadget.title) ? gadget.title : ''
  errors.value = {}
  error.value = ''
  void load()
})

let busy = false
async function save() {
  if (busy) return
  error.value = ''
  const settings = writeConfig(module.value, config.value)
  const name = title.value.trim()
  const { columns, filterId, text } = config.value
  errors.value = {
    title: [...name].length > 255 ? t('dashboard.titleWrong') : undefined,
    board: withBoard.value && !config.value.boardId ? t('dashboard.chooseBoard') : undefined,
    filter: needsFilter.value && !filterId ? t('dashboard.filterMissing') : undefined,
    columns: withColumns.value && columns.length > most ? t('results.limit', { max: n(most), count: n(columns.length) }, most) : undefined,
    text: !uses('gidora:text') ? undefined : !text.trim() ? t('dashboard.textMissing') : tooLong(settings) ? t('dashboard.textTooLong') : undefined,
  }
  if (Object.values(errors.value).some(Boolean)) return focusError('#gadget-form')
  busy = true
  const path = { dashboardId: props.dashboard }
  const body = { title: name || modules.find((m) => m.key === module.value)!.title }
  try {
    let id = props.gadget?.id ?? made
    if (id === undefined) {
      const { data, error: problem } = await api.POST('/rest/api/3/dashboard/{dashboardId}/gadget', { params: { path }, body: { ...body, moduleKey: module.value } })
      if (!data) {
        error.value = t((problem as Schemas['ErrorCollection'] | undefined)?.errors?.gadget ? 'dashboard.full' : 'issue.saveFailed')
        return
      }
      made = id = data.id
    } else {
      const { response } = await api.PUT('/rest/api/3/dashboard/{dashboardId}/gadget/{gadgetId}', { params: { path: { ...path, gadgetId: id } }, body })
      if (!response.ok) throw new Error()
    }
    const { response } = await api.PUT('/rest/api/3/dashboard/{dashboardId}/items/{itemId}/properties/{propertyKey}', {
      params: { path: { dashboardId: String(props.dashboard), itemId: String(id), propertyKey: property } }, body: settings,
    })
    if (!response.ok) throw new Error()
    // Closing tells the page about a new one.
    if (props.gadget) emit('saved', id, false)
    open.value = false
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" wide :title="t(gadget ? 'dashboard.editGadget' : 'dashboard.addGadget')" :dirty="dirty">
    <LoadingSpinner v-if="open && status === 'loading'" />
    <p v-else-if="status === 'failed'" role="alert">{{ t('error.title') }} <AppButton @click="load">{{ t('error.retry') }}</AppButton></p>
    <form v-else-if="open" id="gadget-form" novalidate @submit.prevent="save">
      <FormField v-if="!gadget" :label="t('dashboard.gadget')"><SelectInput v-model="module" :options="modules.map((m) => ({ value: m.key, label: t(m.name) }))" /></FormField>
      <FormField :label="t('web.title')" :hint="t('dashboard.titleHint')" :error="errors.title"><TextInput v-model="title" dir="auto" autocomplete="off" /></FormField>
      <FormField v-if="withFilter" :label="t('dashboard.filter')" :hint="filters.length ? undefined : t('filter.empty')" :error="errors.filter">
        <SearchInput v-model="config.filterId" :options="filterOptions" />
      </FormField>
      <ReportSettings v-if="withBoard || uses('gidora:created-finished')" v-model="config" :module="module" :error="errors.board" />
      <template v-if="uses('gidora:field-counts')">
        <FormField :label="t('actions.field')"><SearchInput v-model="config.field" :options="fieldOptions" /></FormField>
        <FormField :label="t('dashboard.values')" :hint="t('dashboard.valuesHint')"><SelectInput v-model="values" :options="sizeOptions(config.values)" /></FormField>
      </template>
      <template v-if="withColumns">
        <FormField :label="t('dashboard.rows')"><SelectInput v-model="rows" :options="sizeOptions(config.rows)" /></FormField>
        <div role="group" aria-labelledby="gadget-columns">
          <h3 id="gadget-columns" class="font-bold">{{ t('results.columns') }}</h3>
          <p class="text-sm text-muted">{{ t('results.fixed') }}</p>
          <p role="alert" class="font-bold text-accent">{{ errors.columns }}</p>
          <div class="grid gap-x-4 sm:grid-cols-2">
            <CheckBox v-for="c in all" :key="c.id" :label="c.label" :model-value="config.columns.includes(c.id)" @update:model-value="toggle(c.id, $event)"><bdi>{{ c.label }}</bdi></CheckBox>
          </div>
        </div>
      </template>
      <FormField v-if="uses('gidora:text')" :label="t('dashboard.text')" :hint="t('dashboard.textHint')" :error="errors.text"><TextArea v-model="config.text" /></FormField>
    </form>
    <template #footer="{ close }">
      <p role="alert" class="min-w-0 grow basis-60 font-bold text-accent">{{ error }}</p>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="status === 'ready'" type="submit" form="gadget-form" variant="primary">{{ t('action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
