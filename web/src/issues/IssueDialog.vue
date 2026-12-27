<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { isBlank, textLength, type Doc } from '../richtext/doc'
import RichTextEditor from '../richtext/RichTextEditor.vue'
import type { Place } from '../richtext/people'
import { toEditor } from '../richtext/schema'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import { isolate, upload } from './attachments'
import CommentReaders from './CommentReaders.vue'
import EstimateInputs from './EstimateInputs.vue'
import { estimates, estimateChange, invalidEstimate } from './duration'
import DraftFiles from './DraftFiles.vue'
import CustomControl from './CustomControl.vue'
import CustomFields from './CustomFields.vue'
import { isPartField, partField, partFields, partOptions, type Custom, type PartField } from './customFields'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { useTypeStatus } from './useTypeStatus'
import { useChoices, type Lists, type Option } from './choices'
import ParentPicker from './ParentPicker.vue'
import PriorityName from './PriorityName.vue'
import { useSprints } from './useSprints'
import type { Errors, Fields } from './useIssue'

// Creates an issue, or edits all fields of one. With `issue` it edits.
const props = defineProps<{
  moving?: boolean
  missing?: boolean
  destination?: string
  issue?: { metadata: () => Promise<Lists | undefined>; key: string; canAssign: boolean; fields: Fields; save: (changed: Partial<Fields>, readers?: Schemas['Visibility']) => Promise<Errors | undefined> }
  /** Key of the project to suggest for a new issue. */
  project?: string
}>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const router = useRouter()
const session = useSessionStore()
const { option, person, nobody, forProject, people, projects, reporters } = useChoices()
const LAST = 'gidora.project'

const empty = { timetracking: estimates(), security: '', project: '', issuetype: '', summary: '', description: null as Doc | null, assignee: '', reporter: '', priority: '', labels: '', components: [] as Option[], versions: [] as Option[], fixVersions: [] as Option[], duedate: '', parent: '', comment: null as Doc | null, resolution: '' }
type Draft = typeof empty
type Field = keyof Draft
const draft = ref<Draft>({ ...empty })
const before = ref<Draft>({ ...empty })
const lists = ref<Record<'project' | 'issuetype' | 'assignee' | 'priority' | 'resolution', Option[]>>({ project: [], issuetype: [], assignee: [], priority: [], resolution: [] })
const chosenPriority = computed(() => lists.value.priority.find((o) => o.value === draft.value.priority)?.priority)
/** Who can read the comment, if it isn't everyone. */
const readers = ref<Schemas['Visibility']>()
const canAssign = ref(false)
const keys = ref<Record<string, string>>({})
const errors = ref<Errors>({})
const custom = ref<InstanceType<typeof CustomFields>>()
const tabs = ref<Lists['tabs']>()
const order = ref<string[]>([])
const required = ref<string[]>([])
/** The IDs of the types for sub-tasks. */
const subtasks = ref<string[]>([])
const isSubtask = computed(() => subtasks.value.includes(draft.value.issuetype))
const securityOptions = ref<Option[]>([])
const reporterOptions = ref<Option[]>([])
const labels: Record<string, string> = { duedate: 'issue.dueDate', comment: 'comment.text', resolution: 'results.resolution' }
const label = (key: string) => t(labels[key] ?? 'issue.' + key) + (required.value.includes(key) ? ' *' : '')
const parts = ref<Partial<Record<PartField, Option[]>>>({})
const definitions = ref<Custom[]>([])
const eligible = ref<Option[]>([])
const loadingFields = ref(false)
const problem = ref('')
const loadFailed = ref(false)
const noProjects = ref(false)
const busy = ref(false)
const locked = ref(false)
const canAttach = ref(false)
const sprint = ref('')
const scheduleProject = ref('')
const { options: sprintOptions, loading: loadingSprints, failed: sprintFailed, load: loadSprints } = useSprints(() => scheduleProject.value)
const files = ref<File[]>([])
const parentQuery = ref('')
/** The key of the message for each file that wasn't added. */
const reasons = ref(new Map<File, string>())
const created = ref<{ id: string; key: string }>()
const progress = ref('')
let uploads: AbortController | undefined
onBeforeUnmount(() => uploads?.abort())

/** Where the description and the long text fields are, which decides whom they can mention. */
const place = computed<Place>(() => (props.issue ? { issueKey: props.issue.key } : { projectKey: draft.value.project }))

const differs = (field: Field) => JSON.stringify(draft.value[field]) !== JSON.stringify(before.value[field])
const fields = Object.keys(empty) as Field[]
// The project alone is quickly chosen again.
const dirty = computed(() => {
  if (!open.value) return false
  if (created.value) return busy.value
  return !!sprint.value || !!readers.value || files.value.length > 0 || custom.value?.dirty || fields.some((f) => f !== 'project' && differs(f))
})
/** Fills in a value that the person hasn't chosen themselves. */
function suggest(field: 'project' | 'issuetype' | 'priority' | 'resolution' | 'assignee' | 'security', value: string) {
  draft.value[field] = before.value[field] = value
}

let latest = 0
watch(open, (isOpen) => {
  latest++
  uploads?.abort()
  uploads = undefined
  created.value = undefined
  progress.value = ''
  files.value = []
  reasons.value.clear()
  readers.value = undefined
  parentQuery.value = ''
  scheduleProject.value = sprint.value = ''
  canAttach.value = false
  if (!isOpen) return
  definitions.value = []
  order.value = required.value = []
  reporterOptions.value = []
  eligible.value = []
  loadingFields.value = false
  errors.value = {}
  problem.value = ''
  noProjects.value = busy.value = false
  const f = props.issue?.fields
  draft.value = f
    ? {
        security: f.security?.id ?? '', project: f.project?.id ?? '', issuetype: f.issuetype?.id ?? '', summary: f.summary ?? '', description: f.description ?? null,
        reporter: f.reporter?.accountId ?? '', assignee: f.assignee?.accountId ?? '', priority: f.priority?.id ?? '', labels: (f.labels ?? []).join(' '), duedate: f.duedate ?? '',
        timetracking: estimates(f.timetracking), parent: f.parent?.key ?? '', components: partOptions(f.components), versions: partOptions(f.versions), fixVersions: partOptions(f.fixVersions),
        comment: null, resolution: f.resolution?.id ?? '',
      }
    : { ...empty, reporter: session.user?.accountId ?? '' }
  before.value = { ...draft.value }
  locked.value = toEditor(draft.value.description) === null
  const loading = { value: '', label: t('state.loading') }
  lists.value = f
    ? { project: [], resolution: [], issuetype: [option('type', f.issuetype)], priority: [option('priority', f.priority)], assignee: [f.assignee ? person(f.assignee) : nobody()] }
    : { project: [loading], resolution: [], issuetype: [loading], priority: [loading], assignee: [nobody()] }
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
  const types = (options: Option[], usual: string) => {
    if (mine !== latest) return ''
    lists.value.issuetype = options
    if (!options.some(o => o.value === draft.value.issuetype)) suggest('issuetype', usual)
    return draft.value.issuetype
  }
  loadFailed.value = false
  canAssign.value = false
  canAttach.value = false
  const permission = props.issue ? { assign: props.issue.canAssign, attach: false, schedule: false } : api.GET('/rest/api/3/mypermissions', {
    params: { query: { projectId: project, permissions: 'ASSIGN_ISSUES,CREATE_ATTACHMENTS,SCHEDULE_ISSUES' } },
  }).then(({ data }) => ({
    assign: data?.permissions?.ASSIGN_ISSUES?.havePermission,
    schedule: !!data?.permissions?.SCHEDULE_ISSUES?.havePermission,
    attach: !!data?.permissions?.CREATE_ATTACHMENTS?.havePermission,
  })).catch(() => undefined)
  const [list, allowed, named] = await Promise.all([people(project, null, props.issue?.key), permission, props.issue ? props.issue.metadata() : forProject(project, types)])
  if (mine !== latest) return
  const users = named?.order.includes('reporter') ? await reporters(f?.reporter ?? session.user) : []
  if (mine !== latest) return
  loadingFields.value = false
  if (!named || !list || allowed?.assign === undefined || !users) {
    loadFailed.value = true
    return
  }
  reporterOptions.value = users
  canAssign.value = allowed.assign
  canAttach.value = allowed.attach
  scheduleProject.value = allowed.schedule ? project : ''
  if (!allowed.schedule) sprint.value = ''
  eligible.value = list.filter(o => o.value)
  if (f?.assignee && !list.some(o => o.value === f.assignee?.accountId)) list.push(person(f.assignee))
  if (!list.some(o => o.value === draft.value.assignee)) suggest('assignee', '')
  lists.value.assignee = list
  securityOptions.value = named.security
  if (!f && !differs('security')) suggest('security', named.defaultLevel)
  tabs.value = named.tabs
  order.value = named.order
  required.value = named.required
  subtasks.value = named.subtasks
  errors.value = {}
  definitions.value = named.custom
  parts.value = named.parts
  lists.value.issuetype = named.issuetype
  lists.value.priority = named.priority
  // People should think about a required resolution, so it starts empty.
  const undecided = !draft.value.resolution && required.value.includes('resolution')
  lists.value.resolution = [...(undecided ? [{ value: '', label: t('resolution.choose') }] : []), ...named.resolution]
  if (!undecided && !named.resolution.some(o => o.value === draft.value.resolution)) suggest('resolution', named.usualResolution)
  const has = (field: 'issuetype' | 'priority') => lists.value[field].some((o) => o.value === draft.value[field])
  if (!props.moving && !has('issuetype')) suggest('issuetype', named.usualType || (named.issuetype[0]?.value ?? ''))
  if (named.priority.length && !has('priority')) suggest('priority', named.usual || (named.priority[0]?.value ?? ''))
  if (props.moving) {
    await nextTick()
    if (mine === latest) document.querySelector<HTMLElement>('#issue-form input, #issue-form select, #issue-form [contenteditable=true]')?.focus()
  }
}
watch(() => draft.value.project, (project) => {
  if (!open.value || props.issue) return
  latest++
  order.value = []
  canAttach.value = false
  scheduleProject.value = sprint.value = ''
  delete errors.value.sprint
  suggest('security', '')
  draft.value.parent = parentQuery.value = ''
  for (const field of partFields) draft.value[field] = []
  if (project) void loadChoices(project)
  else loadingFields.value = false
}, { flush: 'sync' })

/** The parent that the issue has now, for the list of parents. */
const parentNow = computed(() => {
  const parent = props.issue?.fields.parent
  return parent ? { value: parent.key!, label: `${parent.key} ${parent.fields?.summary}` } : undefined
})
const { choices: typeStatuses, target: typeStatus, problem: typeProblem } = useTypeStatus(() => props.issue?.fields, () => open.value && !props.moving ? draft.value.issuetype : undefined)
function changeType(value: string) {
  draft.value.issuetype = value
  if (!props.issue && draft.value.project) void loadChoices(draft.value.project)
}
const shown = (field: Field) => (!props.moving && ['project', 'issuetype', 'summary', 'parent'].includes(field)) || order.value.includes(field)
const noComment = () => !draft.value.comment || isBlank(draft.value.comment)
const words = (text: string) => text.split(/\s+/).filter(Boolean)
function check(): typeof errors.value {
  const d = draft.value
  const summary = d.summary.trim()
  return {
    ...(!props.moving && !d.project && { project: t('issue.projectMissing') }),
    ...(!props.moving && !d.issuetype && d.project && { issuetype: t('issue.typeMissing') }),
    ...(!props.moving && !summary && { summary: t('issue.summaryMissing') }),
    ...(!props.moving && [...summary].length > 255 && { summary: t('issue.summaryTooLong') }),
    ...(shown('description') && textLength(d.description) > 32767 && { description: t('issue.descriptionTooLong') }),
    ...(shown('comment') && textLength(d.comment) > 32767 && { comment: t('comment.tooLong') }),
    ...(!props.moving && isSubtask.value && !d.parent && (!props.issue || differs('issuetype') || differs('parent')) && { parent: t('parent.missing') }),
    ...(shown('timetracking') && invalidEstimate(d.timetracking) && { timetracking: t('work.invalid') }),
    ...(shown('labels') && words(d.labels).some((label) => [...label].length > 255) && { labels: t('issue.labelTooLong') }),
  }
}
function toFields(changed: Field[], extra: Fields): Partial<Fields> {
  const d = draft.value
  const all: Record<Field, unknown> = {
    security: d.security ? { id: d.security } : null, project: { id: d.project }, issuetype: { id: d.issuetype, statusId: typeStatus.value || undefined }, priority: { id: d.priority }, summary: d.summary.trim(), description: d.description,
    reporter: { accountId: d.reporter }, assignee: d.assignee ? { accountId: d.assignee } : null, labels: words(d.labels), duedate: d.duedate || null,
    timetracking: estimateChange(d.timetracking, before.value.timetracking),
    ...Object.fromEntries(partFields.map((f) => [f, d[f].map((c) => ({ id: c.value }))])) as Record<PartField, unknown>,
    comment: d.comment, resolution: { id: d.resolution }, parent: d.parent ? { key: d.parent } : null,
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
  const known = [...fields.filter(shown), ...definitions.value.map(f => f.key)].filter((f) => found[f])
  if (props.moving && found.assignee && !shown('assignee')) problem.value = t('screens.assignment')
  else if (props.moving && found.comment && !shown('comment')) problem.value = t('screens.commenting')
  else if (props.moving && found.transition) problem.value = t('board.stale')
  else if (known.length === 0) problem.value = t(found.security ? 'security.denied' : 'issue.saveFailed')
  return showErrors(Object.fromEntries(known.map((f) => [f, t(f === 'security' ? 'security.denied' : f === 'parent' ? 'parent.refused' : f === 'issuetype' && props.issue ? 'parent.typeRefused' : 'issue.refused')])))
}

async function submit() {
  if (busy.value || created.value || loadingFields.value || loadFailed.value) return
  if (files.value.length && !canAttach.value) {
    document.querySelector<HTMLElement>('#issue-form [role=alert][tabindex]')?.focus()
    return
  }
  problem.value = ''
  const wrong = check()
  if (typeProblem.value) wrong.issuetype = typeProblem.value
  for (const f of fields) {
    if (!shown(f) || !required.value.includes(f) || (props.issue && !props.moving && !differs(f)) || wrong[f]) continue
    // Then the server knows whether a component names someone.
    if (f === 'assignee' && !props.issue && draft.value.components.length) continue
    const v = draft.value[f]
    if (!v || (f === 'timetracking' && !Object.values(draft.value.timetracking).some(Boolean)) || (Array.isArray(v) && !v.length) || (typeof v === 'string' && !v.trim()) || (f === 'comment' && noComment())) wrong[f] = t(f === 'comment' ? 'comment.missing' : 'screens.missing')
  }
  const extra = custom.value?.collect(wrong) ?? {}
  if (Object.keys(wrong).length > 0) return showErrors(wrong)
  errors.value = {}
  busy.value = true
  if (props.issue) {
    // What the list shows is what the issue gets, also when the default changes meanwhile.
    const changed = fields.filter(f => shown(f) && (f === 'resolution' || (f === 'comment' ? !noComment() : differs(f))))
    const failed = props.moving || changed.length > 0 || Object.keys(extra).length ? await props.issue.save(toFields(changed, extra), changed.includes('comment') ? readers.value : undefined) : undefined
    if (failed) await refused(failed)
    else open.value = false
  } else {
    const mine = latest
    const saved = await create(extra, mine)
    if (mine !== latest) return
    if (saved) {
      created.value = saved
      if (files.value.length) return sendFiles()
      return finish()
    }
  }
  busy.value = false
}

async function finish() {
  if (!created.value) return
  const { key } = created.value
  open.value = false
  await nextTick()
  await router.push(`/browse/${key}`)
}

async function sendFiles() {
  if (uploads || !created.value) return
  const { id } = created.value
  const controller = new AbortController()
  uploads = controller
  busy.value = true
  const failed: File[] = []
  await nextTick()
  if (controller.signal.aborted) return
  document.querySelector<HTMLElement>('#created-issue')?.focus()
  for (const file of files.value) {
    progress.value = t('attachment.uploading', { name: isolate(file.name) })
    const { problem: reason } = await upload(id, file, controller.signal)
    if (controller.signal.aborted) return
    if (!reason) continue
    failed.push(file)
    reasons.value.set(file, reason)
  }
  uploads = undefined
  files.value = failed
  progress.value = ''
  busy.value = false
  if (!failed.length) await finish()
}

async function create(extra: Fields, mine: number) {
  // Left out when empty, except what every issue has.
  const given = fields.filter(f => {
    if (!shown(f)) return false
    if (f === 'security') return draft.value.security !== 'default' && (!!draft.value.security || differs(f))
    if (f === 'reporter' && !differs(f) && !required.value.includes(f)) return false
    if (f === 'timetracking') return differs(f)
    if (isPartField(f)) return draft.value[f].length > 0
    return draft.value[f] && (f !== 'assignee' || canAssign.value)
  })
  try {
    const input = { ...toFields(given, extra), ...(sprint.value && !isSubtask.value && { sprint: Number(sprint.value) }) }
    const { data, error, response } = await api.POST('/rest/api/3/issue', { body: { fields: input } })
    if (mine !== latest) return
    if (data?.key) {
      try {
        localStorage.setItem(LAST, keys.value[draft.value.project] ?? '')
      } catch {
        // A full store mustn't turn a saved issue into a failed creation.
      }
      return { id: data.id ?? data.key, key: data.key }
    }
    const found = (error as { errors?: Errors } | undefined)?.errors ?? {}
    if (sprint.value && (response.status === 404 || found.sprint)) {
      await loadSprints()
      if (mine !== latest) return
      sprint.value = ''
      busy.value = false
      if (sprintOptions.value.length > 1) await showErrors({ sprint: t('sprint.unavailable') })
      else problem.value = t('sprint.unavailable')
      return
    }
    busy.value = false
    await refused(found)
  } catch {
    if (mine !== latest) return
    busy.value = false
    await refused({})
  }
}
</script>

<template>
  <AppDialog :open="open" @update:open="(!moving || !busy) && (open = $event)" wide :title="created ? t('attachment.created') : moving ? t('board.moveCard', { key: issue?.key }) : issue ? t('issue.editTitle', { key: issue.key }) : t('issue.create')" :dirty="dirty">
    <template v-if="created">
      <RouterLink id="created-issue" :to="`/browse/${created.key}`" class="inline-flex min-h-11 items-center font-bold text-accent underline"><bdi>{{ created.key }}</bdi></RouterLink>
      <p role="status" class="wrap-anywhere">{{ progress }}</p>
      <div role="alert" class="wrap-anywhere font-bold text-accent">
        <p v-for="(file, i) in busy ? [] : files" :key="i">{{ t(reasons.get(file) ?? 'attachment.failed', { name: isolate(file.name) }) }}</p>
      </div>
    </template>
    <p v-else-if="noProjects">{{ session.administrator ? t('issue.noProjectsAdmin') : t('issue.noProjects') }}</p>
    <form v-else-if="open" id="issue-form" :inert="busy && !issue" novalidate @submit.prevent="submit">
      <div role="alert">
        <div v-if="loadFailed" class="mb-4 flex flex-wrap items-center gap-4 rounded border border-accent p-3">
          <p class="min-w-0 grow">{{ t(missing ? 'issue.notFoundText' : 'issue.choicesFailed') }}</p>
          <AppButton @click="load">{{ t('error.retry') }}</AppButton>
        </div>
      </div>
      <p v-if="moving && destination" class="mb-4 wrap-anywhere">{{ t('workflow.target') }} <bdi>{{ destination }}</bdi></p>
      <p v-if="issue && !moving" class="mb-4 wrap-anywhere">{{ t('issue.project') }} * <bdi>{{ issue.fields.project?.name }}</bdi></p>
      <FormRow v-if="!moving">
        <FormField v-if="!issue" :label="t('issue.project') + ' *'" :error="errors.project"><SelectInput v-model="draft.project" :options="lists.project" /></FormField>
        <FormField :label="t('issue.type') + ' *'" :error="errors.issuetype"><SelectInput :model-value="draft.issuetype" @update:model-value="changeType" :options="lists.issuetype" /></FormField>
        <FormField v-if="typeStatuses.length" :label="t('issue.status')"><SelectInput v-model="typeStatus" :options="typeStatuses" /></FormField>
      </FormRow>
      <FormField v-if="!moving" :label="t('issue.summary') + ' *'" :error="errors.summary"><TextInput v-model="draft.summary" dir="auto" autocomplete="off" /></FormField>
      <!-- Also for a type without a parent, so that it notices when the level changes. -->
      <ParentPicker v-if="!moving && draft.project && draft.issuetype" v-model="draft.parent" v-model:query="parentQuery" :project="draft.project" :type="draft.issuetype" :current="parentNow" :error="errors.parent" />
      <LoadingSpinner v-if="loadingFields" />
      <p v-else-if="moving && !loadFailed && !order.length">{{ t('issue.noMoveFields') }}</p>
      <CustomFields ref="custom" :tabs="tabs" :order="loadingFields || loadFailed ? [] : order" :required="required" :fields="definitions"
        :initial="issue?.fields" :members="eligible" :errors="errors" :place="place" v-slot="{ field }">
        <p v-if="field === 'description' && locked" class="mb-4 text-sm text-muted">{{ t('issue.descriptionLocked') }}</p>
        <FormField v-else-if="field === 'description'" :label="label(field)" :error="errors.description"><RichTextEditor v-model="draft.description" :place="place" /></FormField>
        <FormField v-else-if="field === 'assignee' && canAssign" :label="label(field)" :hint="!issue && order.includes('components') ? t('component.assigneeHint') : undefined" :error="errors.assignee"><SelectInput v-model="draft.assignee" :options="lists.assignee" /></FormField>
        <p v-else-if="field === 'assignee' && required.includes(field) && !issue && !draft.components.length" class="mb-4 text-accent" role="alert">{{ t('screens.assignment') }}</p>
        <FormField v-else-if="field === 'reporter'" :label="label(field)" :error="errors.reporter"><SelectInput v-model="draft.reporter" :options="reporterOptions" /></FormField>
        <FormField v-else-if="field === 'security'" :label="label(field)" :hint="t(draft.security ? 'security.restricted' : 'security.everyone')" :error="errors.security">
          <SelectInput v-model="draft.security" :options="securityOptions" />
        </FormField>
        <FormField v-else-if="field === 'priority'" :label="label(field)" :error="errors.priority">
          <PriorityName v-if="chosenPriority" :priority="chosenPriority" class="mb-2" />
          <SelectInput v-model="draft.priority" :options="lists.priority" />
        </FormField>
        <FormField v-else-if="field === 'resolution'" :label="label(field)" :error="errors.resolution"><SelectInput v-model="draft.resolution" :options="lists.resolution" /></FormField>
        <template v-else-if="field === 'comment'">
          <FormField :label="label(field)" :error="errors.comment"><RichTextEditor v-model="draft.comment" :place="{ issueKey: issue!.key }" /></FormField>
          <CommentReaders v-model="readers" :issue="issue!.key" />
        </template>
        <FormField v-else-if="field === 'labels'" :label="label(field)" :hint="t('issue.labelsHint')" :error="errors.labels"><TextInput v-model="draft.labels" dir="auto" autocomplete="off" /></FormField>
        <FormField v-else-if="isPartField(field)" :label="label(field)" :error="errors[field]">
          <CustomControl :model-value="draft[field]" :field="partField(field, parts[field] ?? [])" :members="[]" @update:model-value="draft[field] = $event as Option[]" />
        </FormField>
        <EstimateInputs v-else-if="field === 'timetracking'" v-model="draft.timetracking" :error="errors.timetracking" @update:model-value="delete errors.timetracking" />
        <FormField v-else-if="field === 'duedate'" :label="label(field)" :error="errors.duedate"><TextInput v-model="draft.duedate" type="date" /></FormField>
      </CustomFields>
      <LoadingSpinner v-if="loadingSprints" />
      <div v-else-if="sprintFailed" role="alert">
        <p>{{ t('issue.choicesFailed') }}</p>
        <AppButton @click="loadSprints">{{ t('error.retry') }}</AppButton>
      </div>
      <FormField v-else-if="sprintOptions.length > 1 && !isSubtask" :label="t('sprint.title')" :error="errors.sprint">
        <SelectInput v-model="sprint" :options="sprintOptions" @update:model-value="delete errors.sprint" />
      </FormField>
      <DraftFiles v-if="!issue" v-model="files" :allowed="canAttach" :loading="loadingFields" />
    </form>
    <template #footer="{ close }">
      <template v-if="created && !busy">
        <AppButton @click="finish">{{ t('attachment.finish') }}</AppButton>
        <AppButton variant="primary" @click="sendFiles">{{ t('error.retry') }}</AppButton>
      </template>
      <template v-else-if="!created">
        <p role="alert" class="min-w-0 grow wrap-anywhere font-bold text-accent">{{ problem && missing ? t('issue.notFoundText') : problem }}</p>
        <AppButton @click="close">{{ noProjects ? t('action.close') : t('action.cancel') }}</AppButton>
        <AppButton v-if="!noProjects" type="submit" form="issue-form" variant="primary">{{ issue ? t('action.save') : t('action.create') }}</AppButton>
      </template>
    </template>
  </AppDialog>
</template>
