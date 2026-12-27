<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SearchInput from '../ui/SearchInput.vue'
import { unchosen } from '../ui/search'
import TextInput from '../ui/TextInput.vue'
import { assignment, definitions, readAssignment } from './catalog'
import type { Flow } from './graph'
import Replacements from './Replacements.vue'

type Scheme = Schemas['WorkflowSchemeReadResponse']
const props = defineProps<{ project?: string }>()
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()
const display = useNames()
const schemes = ref<Scheme[]>([])
const flows = ref<Flow[]>([])
const types = ref<Schemas['IssueTypeDetails'][]>([])
const projects = ref<{ key: string; schemeId?: string }[]>([])
const projectId = ref('')
const current = ref<Awaited<ReturnType<typeof readAssignment>>>()
const loading = ref(false)
const failed = ref(false)
const busy = ref(false)
const open = ref(false)
const deleting = ref(false)
const removing = ref<Scheme>()
const conflict = ref(false)
const error = ref('')
const invalid = ref(false)
const attempted = ref(false)
const selected = ref('')
const single = ref('')
const name = ref('')
const description = ref('')
const fallback = ref('')
const mappings = ref<Record<string, string>>({})
const targets = ref<Record<string, Record<string, string>>>({})
const selectedScheme = computed(() => schemes.value.find(s => s.id === selected.value))
const usage = (id: string) => projects.value.filter(p => p.schemeId === id)
const options = computed(() => flows.value.map(f => ({ label: f.name, value: f.id })))
function overrides(s?: Scheme) {
  return Object.fromEntries((s?.workflowsForIssueTypes ?? []).flatMap(g => g.issueTypeIds.map(k => [k, g.workflow.id])))
}
const changes = computed(() => {
  const s = selectedScheme.value
  if (!props.project && (!s || !usage(s.id).length)) return []
  const old = current.value?.types ?? overrides(s)
  const next = props.project ? overrides(s) : mappings.value
  return types.value.flatMap(type => {
    const k = type.id!
    const from = old[k] || current.value?.id || s?.defaultWorkflow?.id
    const to = next[k] || (props.project ? s?.defaultWorkflow?.id ?? single.value : fallback.value)
    const choices = flows.value.find(f => f.id === to)?.statuses ?? []
    const removed = flows.value.find(f => f.id === from)?.statuses.filter(x => !choices.some(y => x.id === y.id)) ?? []
    return removed.length ? [{ k, label: display('type', type.name!), choices, removed }] : []
  })
})
watch(changes, () => {
  attempted.value = false
  targets.value = Object.fromEntries(changes.value.map(x => [x.k, {}]))
}, { flush: 'sync' })
const snapshot = () => JSON.stringify([selected.value, single.value, name.value, description.value, fallback.value, mappings.value, targets.value])
const initial = ref('')
function edit(s?: Scheme) {
  conflict.value = false
  error.value = ''
  invalid.value = attempted.value = false
  selected.value = s?.id ?? ''
  name.value = s?.name ?? ''
  description.value = s?.description ?? ''
  fallback.value = s?.defaultWorkflow?.id ?? schemes.value.find(x => x.id === '1')?.defaultWorkflow?.id ?? ''
  mappings.value = overrides(s)
  single.value = current.value?.id ?? ''
  initial.value = snapshot()
  open.value = true
}
async function load() {
  failed.value = false
  loading.value = true
  try {
    const [all, kinds, list] = await Promise.all([api.POST('/rest/api/3/workflowscheme/read', { body: {} }), api.GET('/rest/api/3/issuetype'), definitions()])
    if (!all.data || !kinds.data) throw new Error()
    schemes.value = all.data
    types.value = kinds.data
    flows.value = list
    if (props.project) {
      const project = await api.GET('/rest/api/3/project/{projectIdOrKey}', { params: { path: { projectIdOrKey: props.project } } })
      current.value = await readAssignment(props.project)
      if (!project.data?.id || !current.value) throw new Error()
      projectId.value = project.data.id
      edit(schemes.value.find(s => s.id === current.value?.schemeId))
    } else {
      const usage = await api.GET('/rest/gidora/1/workflow-projects')
      if (!usage.data) throw new Error()
      projects.value = usage.data
    }
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
onMounted(() => { if (!props.project) void load() })
async function save() {
  if (busy.value || conflict.value || unchosen('dialog[open]')) return
  attempted.value = true
  invalid.value = !props.project && (!name.value.trim() || [...name.value.trim()].length > 255)
  if (invalid.value || changes.value.some(x => x.removed.some(y => !targets.value[x.k]?.[y.id]))) return focusError('dialog[open]')
  busy.value = true
  error.value = ''
  const s = selectedScheme.value
  const mappingsByIssueTypeOverride = changes.value.map(x => ({ issueTypeId: x.k, statusMappings: x.removed.map(y => ({ oldStatusId: y.id, newStatusId: targets.value[x.k]![y.id] })) }))
  const entries = Object.entries(mappings.value).filter(([, id]) => id)
  const text = { name: name.value.trim(), description: description.value }
  const workflow = (id: string) => flows.value.find(f => f.id === id)!.name
  try {
    let response: Response
    if (props.project) {
      response = s ? (await api.POST('/rest/api/3/workflowscheme/project/switch', {
        headers: { 'If-Match': current.value?.schemeId + '/' + s.version.versionNumber },
        body: { projectId: projectId.value, targetSchemeId: s.id, mappingsByIssueTypeOverride },
      })).response : (await api.PUT(assignment, {
        params: { path: { projectIdOrKey: props.project } },
        body: { workflowId: single.value, seenSchemeId: current.value?.schemeId, mappingsByIssueTypeOverride },
      })).response
    } else if (s) {
      response = (await api.POST('/rest/api/3/workflowscheme/update', { body: {
        ...text, id: s.id, version: s.version, defaultWorkflowId: fallback.value, statusMappingsByIssueTypeOverride: mappingsByIssueTypeOverride,
        workflowsForIssueTypes: entries.map(([k, workflowId]) => ({ workflowId, issueTypeIds: [k] })),
      } })).response
    } else {
      response = (await api.POST('/rest/api/3/workflowscheme', { body: {
        ...text, defaultWorkflow: workflow(fallback.value), issueTypeMappings: Object.fromEntries(entries.map(([k, id]) => [k, workflow(id)])),
      } })).response
    }
    if (!response.ok) {
      conflict.value = response.status === 409
      invalid.value = !props.project && response.status === 400
      error.value = t(response.status === 409 ? 'workflow.assignConflict' : 'issue.saveFailed')
      return
    }
    open.value = false
    emit('saved')
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}
async function remove() {
  if (busy.value || !removing.value) return
  busy.value = true
  try {
    const { response } = await api.DELETE('/rest/api/3/workflowscheme/{id}', { headers: { 'If-Match': String(removing.value.version.versionNumber) }, params: { path: { id: Number(removing.value.id) } } })
    if (!response.ok) throw new Error()
    deleting.value = false
    await load()
    void catchFocus(() => document.querySelector('#workflow-schemes button'))
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section id="workflow-schemes" class="min-w-0 wrap-anywhere">
    <h2 v-if="!project" class="mt-6 text-lg">{{ t('workflow.schemes') }}</h2>
    <LoadingSpinner v-if="loading" />
    <EmptyState v-else-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <AppButton v-else-if="project" @click="load">{{ t('workflow.byType') }}</AppButton>
    <template v-else>
      <AppButton @click="edit()">{{ t('schemes.add') }}</AppButton>
      <div v-for="s in schemes" :key="s.id" class="border-b border-rule py-2">
        <bdi v-if="s.id === '1'">{{ s.name }}</bdi>
        <div v-else class="flex flex-wrap gap-2">
          <AppButton :id="'workflow-scheme-' + s.id" @click="edit(s)"><bdi>{{ s.name }}</bdi></AppButton>
          <AppButton v-if="!usage(s.id).length" :aria-describedby="'workflow-scheme-' + s.id" @click="removing = s; error = ''; deleting = true">{{ t('schemes.delete') }}</AppButton>
        </div>
        <p><bdi>{{ s.description }}</bdi></p>
        <p>{{ t('workflow.schemeUsage', { total: usage(s.id).length }) }}</p>
        <bdi v-for="p in usage(s.id)" :key="p.key" class="me-2">{{ p.key }}</bdi>
      </div>
    </template>
    <AppDialog v-model:open="deleting" :title="t('schemes.delete')">
      <p><bdi>{{ removing?.name }}</bdi></p>
      <p role="alert" class="text-accent">{{ error }}</p>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" :disabled="busy" @click="remove">{{ t('action.delete') }}</AppButton>
      </template>
    </AppDialog>
    <AppDialog v-model:open="open" :dirty="snapshot() !== initial" :title="t('workflow.schemes')">
      <div :inert="busy">
        <template v-if="project">
          <FormField :label="t('workflow.schemes')"><SearchInput v-model="selected" :options="[{ value: '', label: t('workflow.allTypes') }, ...schemes.map(s => ({ value: s.id, label: s.name }))]" /></FormField>
          <FormField v-if="!selected" :label="t('workflow.one')"><SearchInput v-model="single" :options="options" /></FormField>
          <template v-else>
            <p v-for="type in types" :key="type.id"><bdi>{{ display('type', type.name!) }}</bdi> — <bdi>{{ flows.find(f => f.id === (overrides(selectedScheme)[type.id!] ?? selectedScheme?.defaultWorkflow?.id))?.name }}</bdi></p>
          </template>
        </template>
        <template v-else>
          <FormField :label="t('project.name')" :error="invalid ? t('types.schemeInvalid') : ''"><TextInput v-model="name" dir="auto" /></FormField>
          <FormField :label="t('issue.description')"><TextInput v-model="description" dir="auto" /></FormField>
          <FormField :label="t('workflow.fallback')"><SearchInput v-model="fallback" :options="options" /></FormField>
          <FormField v-for="type in types" :key="type.id" :label="display('type', type.name!)">
            <SearchInput v-model="mappings[type.id!]" :options="[{ value: '', label: t('workflow.fallback') }, ...options]" />
          </FormField>
        </template>
        <div v-for="x in changes" :key="x.k">
          <h3><bdi>{{ x.label }}</bdi></h3>
          <Replacements v-model="targets[x.k]!" :removed="x.removed" :choices="x.choices" :attempted="attempted" />
        </div>
      </div>
      <p role="alert" class="text-accent">{{ error }}</p>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton v-if="conflict" @click="open = false; emit('saved')">{{ t('workflow.reload') }}</AppButton>
        <AppButton v-else variant="primary" :disabled="busy" @click="save">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
