<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { textLength, type Doc } from '../richtext/doc'
import RichTextEditor from '../richtext/RichTextEditor.vue'
import { toEditor } from '../richtext/schema'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import CustomFields from './CustomFields.vue'
import type { Custom } from './customFields'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { useChoices, type Lists, type Option } from './choices'
import type { Errors, Fields } from './useIssue'

// Creates an issue, or edits all fields of one. With `issue` it edits.
const props = defineProps<{
  issue?: { metadata: () => Promise<Lists | undefined>; key: string; canAssign: boolean; fields: Fields; save: (changed: Partial<Fields>) => Promise<Errors | undefined> }
  /** Key of the project to suggest for a new issue. */
  project?: string
}>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const router = useRouter()
const session = useSessionStore()
const { option, person, nobody, forProject, people, projects } = useChoices()
const LAST = 'gidora.project'

const empty = { project: '', issuetype: '', summary: '', description: null as Doc | null, assignee: '', priority: '', labels: '', duedate: '' }
type Draft = typeof empty
type Field = keyof Draft
const draft = ref<Draft>({ ...empty })
const before = ref<Draft>({ ...empty })
const lists = ref<Record<'project' | 'issuetype' | 'assignee' | 'priority', Option[]>>({ project: [], issuetype: [], assignee: [], priority: [] })
const canAssign = ref(false)
const keys = ref<Record<string, string>>({})
const errors = ref<Errors>({})
const custom = ref<InstanceType<typeof CustomFields>>()
const definitions = ref<Custom[]>([])
const eligible = ref<Option[]>([])
const loadingFields = ref(false)
const problem = ref('')
const loadFailed = ref(false)
const noProjects = ref(false)
const busy = ref(false)
const locked = ref(false)

const differs = (field: Field) => JSON.stringify(draft.value[field]) !== JSON.stringify(before.value[field])
const fields = Object.keys(empty) as Field[]
// The project alone is quickly chosen again.
const dirty = computed(() => open.value && (custom.value?.dirty || fields.some((f) => f !== 'project' && differs(f))))
/** Fills in a value that the person hasn't chosen themselves. */
function suggest(field: 'project' | 'issuetype' | 'priority' | 'assignee', value: string) {
  draft.value[field] = before.value[field] = value
}

let latest = 0
watch(open, (isOpen) => {
  latest++
  if (!isOpen) return
  definitions.value = []
  eligible.value = []
  loadingFields.value = false
  errors.value = {}
  problem.value = ''
  noProjects.value = busy.value = false
  const f = props.issue?.fields
  draft.value = f
    ? {
        project: f.project?.id ?? '', issuetype: f.issuetype?.id ?? '', summary: f.summary ?? '', description: f.description ?? null,
        assignee: f.assignee?.accountId ?? '', priority: f.priority?.id ?? '', labels: (f.labels ?? []).join(' '), duedate: f.duedate ?? '',
      }
    : { ...empty }
  before.value = { ...draft.value }
  locked.value = toEditor(draft.value.description) === null
  const loading = { value: '', label: t('state.loading') }
  lists.value = f
    ? { project: [], issuetype: [option('type', f.issuetype)], priority: [option('priority', f.priority)], assignee: [f.assignee ? person(f.assignee) : nobody()] }
    : { project: [loading], issuetype: [loading], priority: [loading], assignee: [nobody()] }
  void load()
}, { immediate: true })

async function load() {
  loadFailed.value = false
  const f = props.issue?.fields
  if (f) return loadChoices(f.project?.id ?? '')
  const mine = latest
  const all = await projects()
  if (mine !== latest) return
  if (!all) {
    loadFailed.value = true
    return
  }
  noProjects.value = all.length === 0
  keys.value = Object.fromEntries(all.map((p) => [p.value, p.key]))
  const wanted = [props.project, localStorage.getItem(LAST)].map((key) => all.find((p) => p.key === key)).find(Boolean) ?? (all.length === 1 ? all[0] : undefined)
  lists.value.project = wanted ? all : [{ value: '', label: t('issue.chooseProject') }, ...all]
  if (draft.value.project) void loadChoices(draft.value.project)
  else if (wanted) suggest('project', wanted.value) // the watcher below goes on
  else lists.value.issuetype = lists.value.priority = [{ value: '', label: '–' }]
}

/** Fetches the lists for a project, and keeps what was chosen if it's there. */
async function loadChoices(project: string) {
  const mine = ++latest
  const f = props.issue?.fields
  loadingFields.value = true
  const types = (options: Option[]) => {
    if (mine !== latest) return
    lists.value.issuetype = options
    if (!options.some(o => o.value === draft.value.issuetype)) suggest('issuetype', options[0]?.value ?? '')
  }
  loadFailed.value = false
  canAssign.value = false
  const permission = props.issue ? props.issue.canAssign : api.GET('/rest/api/3/mypermissions', {
    params: { query: { projectId: project, permissions: 'ASSIGN_ISSUES' } },
  }).then(({ data }) => data?.permissions?.ASSIGN_ISSUES?.havePermission).catch(() => undefined)
  void Promise.all([people(project), permission]).then(([list, allowed]) => {
    if (mine !== latest) return
    if (!list || allowed === undefined) {
      loadFailed.value = true
      return
    }
    canAssign.value = allowed
    eligible.value = list.filter(o => o.value)
    if (f?.assignee && !list.some(o => o.value === f.assignee?.accountId)) list.push(person(f.assignee))
    lists.value.assignee = list
  })
  const named = await (props.issue ? props.issue.metadata() : forProject(project, types))
  if (mine !== latest) return
  loadingFields.value = false
  if (!named) {
    if (!f && !draft.value.priority) lists.value.priority = [{ value: '', label: '–' }]
    loadFailed.value = true
    return
  }
  definitions.value = named.custom
  lists.value.issuetype = named.issuetype
  lists.value.priority = named.priority
  const has = (field: 'issuetype' | 'priority') => lists.value[field].some((o) => o.value === draft.value[field])
  if (!has('issuetype')) suggest('issuetype', named.issuetype[0]?.value ?? '')
  if (!has('priority')) suggest('priority', named.usual || (named.priority[0]?.value ?? ''))
}
watch(() => draft.value.project, (project) => {
  if (!open.value || props.issue) return
  latest++
  eligible.value = []
  lists.value.assignee = [nobody()]
  suggest('assignee', '')
  if (project) void loadChoices(project)
  else loadingFields.value = false
}, { flush: 'sync' })

const words = (text: string) => text.split(/\s+/).filter(Boolean)
function check(): typeof errors.value {
  const d = draft.value
  const summary = d.summary.trim()
  return {
    ...(!d.project && { project: t('issue.projectMissing') }),
    ...(!d.issuetype && d.project && { issuetype: t('issue.typeMissing') }),
    ...(!summary && { summary: t('issue.summaryMissing') }),
    ...([...summary].length > 255 && { summary: t('issue.summaryTooLong') }),
    ...(textLength(d.description) > 32767 && { description: t('issue.descriptionTooLong') }),
    ...(words(d.labels).some((label) => [...label].length > 255) && { labels: t('issue.labelTooLong') }),
  }
}
function toFields(changed: Field[], extra: Fields): Partial<Fields> {
  const d = draft.value
  const all: Record<Field, unknown> = {
    project: { id: d.project }, issuetype: { id: d.issuetype }, priority: { id: d.priority }, summary: d.summary.trim(), description: d.description,
    assignee: d.assignee ? { accountId: d.assignee } : null, labels: words(d.labels), duedate: d.duedate || null,
  }
  return { ...Object.fromEntries(changed.map((f) => [f, all[f]])), ...extra }
}

async function showErrors(found: Errors) {
  errors.value = found
  await nextTick()
  document.querySelector<HTMLElement>('#issue-form [aria-invalid=true]')?.focus()
}
/** Shows what the server refused, in the person's own language. */
function refused(found: Errors) {
  const known = [...fields, ...definitions.value.map(f => f.key)].filter((f) => found[f])
  if (known.length === 0) problem.value = t('issue.saveFailed')
  return showErrors(Object.fromEntries(known.map((f) => [f, t('issue.refused')])))
}

async function submit() {
  if (busy.value) return
  problem.value = ''
  const wrong = check()
  const extra = custom.value?.collect(wrong) ?? {}
  if (Object.keys(wrong).length > 0) return showErrors(wrong)
  errors.value = {}
  busy.value = true
  if (props.issue) {
    const changed = fields.filter(differs)
    const failed = changed.length > 0 || Object.keys(extra).length ? await props.issue.save(toFields(changed, extra)) : undefined
    if (failed) await refused(failed)
    else open.value = false
  } else {
    const key = await create(extra)
    if (key) {
      open.value = false
      await nextTick()
      await router.push(`/browse/${key}`)
    }
  }
  busy.value = false
}
async function create(extra: Fields) {
  // Left out when empty, except what every issue has.
  const given = fields.filter((f) => draft.value[f] && (f !== 'assignee' || canAssign.value))
  try {
    const { data, error } = await api.POST('/rest/api/3/issue', { body: { fields: toFields(given, extra) as Fields } })
    if (data?.key) {
      localStorage.setItem(LAST, keys.value[draft.value.project] ?? '')
      return data.key
    }
    await refused((error as { errors?: Errors } | undefined)?.errors ?? {})
  } catch {
    await refused({})
  }
}
</script>

<template>
  <AppDialog v-model:open="open" wide :title="issue ? t('issue.editTitle', { key: issue.key }) : t('issue.create')" :dirty="dirty">
    <p v-if="noProjects">{{ session.administrator ? t('issue.noProjectsAdmin') : t('issue.noProjects') }}</p>
    <form v-else-if="open" id="issue-form" novalidate @submit.prevent="submit">
      <div role="alert">
        <div v-if="loadFailed" class="mb-4 flex flex-wrap items-center gap-4 rounded border border-accent p-3">
          <p class="min-w-0 grow">{{ t('issue.choicesFailed') }}</p>
          <AppButton @click="load">{{ t('error.retry') }}</AppButton>
        </div>
      </div>
      <FormRow>
        <FormField v-if="!issue" :label="t('issue.project')" :error="errors.project"><SelectInput v-model="draft.project" :options="lists.project" /></FormField>
        <FormField :label="t('issue.type')" :error="errors.issuetype"><SelectInput v-model="draft.issuetype" :options="lists.issuetype" /></FormField>
      </FormRow>
      <FormField :label="t('issue.summary')" :error="errors.summary"><TextInput v-model="draft.summary" dir="auto" autocomplete="off" /></FormField>
      <p v-if="locked" class="mb-4 text-sm text-muted">{{ t('issue.descriptionLocked') }}</p>
      <FormField v-else :label="t('issue.description')" :error="errors.description"><RichTextEditor v-model="draft.description" :place="issue ? { issueKey: issue.key } : { projectKey: draft.project }" /></FormField>
      <FormRow>
        <FormField v-if="canAssign" :label="t('issue.assignee')" :error="errors.assignee"><SelectInput v-model="draft.assignee" :options="lists.assignee" /></FormField>
        <FormField :label="t('issue.priority')" :error="errors.priority"><SelectInput v-model="draft.priority" :options="lists.priority" /></FormField>
      </FormRow>
      <FormRow>
        <FormField :label="t('issue.labels')" :hint="t('issue.labelsHint')" :error="errors.labels"><TextInput v-model="draft.labels" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('issue.dueDate')" :error="errors.duedate"><TextInput v-model="draft.duedate" type="date" /></FormField>
      </FormRow>
      <LoadingSpinner v-if="loadingFields" />
      <CustomFields ref="custom" :fields="definitions" :initial="issue?.fields" :members="eligible" :errors="errors" />
    </form>
    <template #footer="{ close }">
      <p role="alert" class="grow font-bold text-accent">{{ problem }}</p>
      <AppButton @click="close">{{ noProjects ? t('action.close') : t('action.cancel') }}</AppButton>
      <AppButton v-if="!noProjects" type="submit" form="issue-form" variant="primary">{{ issue ? t('action.save') : t('action.create') }}</AppButton>
    </template>
  </AppDialog>
</template>
