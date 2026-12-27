<script setup lang="ts">
import { computed, nextTick, onMounted, ref, toRaw, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus, focusError } from '../app/focus'
import { pageTitle } from '../app/title'
import { useUnsaved } from '../app/unsaved'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import PageHeader from '../ui/PageHeader.vue'
import { useActionText, type ActionNames } from './actions'
import { readDrafts, statusList } from './catalog'
import { fromDraft, remains, seenStatuses, toDraft, type Draft, type Problem } from './drafts'
import { definition, destinations, graph, isNew, migrations, missingNames, nextMove, reachable, wrongAction, type Flow, type Move, type Status } from './graph'
import MoveDialog from './MoveDialog.vue'
import RenameDialog from './RenameDialog.vue'
import Replacements from './Replacements.vue'
import { useRuleText, type Named } from './rules'
import StatusDialog from './StatusDialog.vue'
import WorkflowDiagram from './WorkflowDiagram.vue'

/** `editing` shows the draft instead of the published workflow. `notice` says what was just done. */
const props = defineProps<{ flow: Flow; draft?: Draft; editing: boolean; notice: string; choices: Status[]; screens: { id: string; name: string }[]; named: Named & ActionNames; count: number }>()
const emit = defineEmits<{ reload: []; go: [path: string, notice: string] }>()
const { t } = useI18n()
const display = useNames()
const { formatTime } = useDates()
const named = ref({ ...props.named, people: { ...props.named.people }, fields: props.named.fields.map(f => ({ ...f })) })
const rules = useRuleText(() => named.value)
const does = useActionText(() => named.value)
const category = { TODO: 'name.toDo', IN_PROGRESS: 'name.inProgress', DONE: 'name.done' }
/** The draft on the server, if this is one. */
const stored = ref(props.editing ? props.draft : undefined)
const first = stored.value ? fromDraft(toRaw(stored.value), props.flow.name, props.choices) : props.flow
/** What is saved. For a draft, that isn't the published workflow. */
const base = ref(first)
const published = computed(() => stored.value ? props.flow : base.value)
const draft = ref(structuredClone(toRaw(first)))
/** Statuses as the person saw them. A shared edit that isn't saved yet is compared with these. */
const choices = ref(stored.value ? seenStatuses(stored.value, props.choices) : [...props.choices])
if (!stored.value) remember(props.flow.statuses)
const statusDialog = useTemplateRef('statusDialog')
const moveDialog = useTemplateRef('moveDialog')
const renameDialog = useTemplateRef('renameDialog')
const initial = computed(() => draft.value.moves.find(m => m.type === 'INITIAL')!)
const reached = computed(() => reachable(draft.value))
const rows = computed(() => draft.value.statuses.map(s => ({
  status: s,
  out: destinations(draft.value, s.id),
  incoming: draft.value.moves.filter(m => m.toStatusReference === s.id),
})))
const removed = computed(() => published.value.statuses.filter(s => !draft.value.statuses.some(x => x.id === s.id)))
const targets = ref(savedTargets())
const attempted = ref(false)
const leaving = ref(false)
const dirty = computed(() => !leaving.value && (JSON.stringify(base.value) !== JSON.stringify(draft.value) ||
  !!stored.value && JSON.stringify(chosen(targets.value)) !== JSON.stringify(chosen(savedTargets()))))
useUnsaved(() => dirty.value)
const busy = ref(false)
const conflict = ref<'' | 'workflow.conflict' | 'workflow.statusConflict' | 'draft.conflict' | 'draft.changed'>('')
const saved = ref(false)
const notice = ref('')
// A live region only speaks when it changes.
onMounted(async () => {
  await nextTick()
  notice.value = props.notice
})
const discarding = ref(false)
const discardError = ref('')
const repairs = useTemplateRef<HTMLElement>('repairs')
const older = useTemplateRef<HTMLElement>('older')
/** The draft was started from a version that isn't the published one any more. */
const stale = computed(() => !!stored.value && draft.value.version.versionNumber !== props.flow.version.versionNumber)
const problems = computed(() => (stored.value?.problems ?? []).filter(p => remains(p, base.value, draft.value)))
const address = computed(() => '/workflows/' + props.flow.id)
const reloadButton = useTemplateRef('reloadButton')
const error = ref('')
const names = ref('')

function savedTargets(): Record<string, string> {
  return Object.fromEntries((stored.value?.statusMappings ?? []).map(m => [m.oldStatusReference, m.newStatusReference]))
}
/** Only the replacements that are needed and possible. */
function chosen(all: Record<string, string>) {
  return migrations(removed.value.filter(s => draft.value.statuses.some(x => x.id === all[s.id])), all)
}

function focusStatus(id: string) {
  void catchFocus(() => document.getElementById('status-' + id))
}

function applyStatus(status: Status) {
  const f = draft.value
  const old = f.statuses.find(s => s.id === status.id)
  if (old) Object.assign(old, status)
  else {
    f.statuses.push(status)
    f.moves.push(nextMove(f, status))
    delete targets.value[status.id]
  }
}

function reorder(index: number, step: number) {
  const list = draft.value.statuses
  const [status] = list.splice(index, 1)
  list.splice(index + step, 0, status!)
  focusStatus(status!.id)
}

function remove(index: number) {
  const f = draft.value
  const id = f.statuses[index]!.id
  f.statuses.splice(index, 1)
  if (initial.value.toStatusReference === id) initial.value.toStatusReference = f.statuses[0]!.id
  f.moves = f.moves.filter(m => {
    m.links = m.links.filter(l => l.fromStatusReference !== id)
    return m.toStatusReference !== id && (m.type !== 'DIRECTED' || m.links.length > 0)
  })
  for (const key in targets.value) if (targets.value[key] === id) delete targets.value[key]
  focusStatus(f.statuses[Math.min(index, f.statuses.length - 1)]!.id)
}

function applyMove(move: Move) {
  const old = draft.value.moves.find(m => m.id === move.id)
  if (old) Object.assign(old, move)
  else draft.value.moves.push(move)
  // The problem that led to the dialog may be gone.
  void catchFocus(() => document.getElementById('status-' + move.toStatusReference))
}

function removeMove(move: Move) {
  draft.value.moves = draft.value.moves.filter(m => m.id !== move.id)
  focusStatus(move.toStatusReference)
}

function remember(statuses: Status[]) {
  for (const s of statuses) {
    const index = choices.value.findIndex(x => x.id === s.id)
    if (index < 0) choices.value.push(s)
    else choices.value[index] = s
  }
}

function renamed(name: string, versionNumber: number) {
  // The draft goes on from the new version.
  for (const f of [base.value, draft.value]) Object.assign(f, { name, version: { ...f.version, versionNumber } })
  pageTitle.value = name
  saved.value = true
}

/** Goes from the diagram, or from a problem, to a status in the list. */
function openStatus(id = '') {
  document.getElementById('status-' + id)?.focus()
}
function openMove(id = '') {
  const move = draft.value.moves.find(m => m.id === id)
  if (move) moveDialog.value?.show(move)
}

function describe(p: Problem) {
  const name = p.statusReference ? display('status', draft.value.statuses.find(s => s.id === p.statusReference)?.name)
    : draft.value.moves.find(m => m.id === p.transitionId)?.name
  const texts = {
    statusDeleted: 'draft.statusDeleted', statusName: 'draft.statusName', statusChanged: 'draft.statusChanged', unreachable: 'workflow.unreachable',
    screen: 'draft.screen', rule: 'draft.rule', action: 'draft.action',
  }
  return t(texts[p.type], { name: `\u2068${name}\u2069` })
}
/** Publishing the draft may now replace the version that is published today. */
function keep() {
  draft.value.version = { ...props.flow.version }
  void catchFocus(() => document.querySelector('main h1'))
}
/** Gives up what the draft does to a shared status that someone else has changed. */
function takeCurrent(p: Problem) {
  const now = props.choices.find(s => s.id === p.statusReference)
  const mine = draft.value.statuses.find(s => s.id === p.statusReference)
  if (!now || !mine || !stored.value) return
  Object.assign(mine, now)
  remember([now])
  stored.value = { ...stored.value, problems: stored.value.problems.filter(x => toRaw(x) !== toRaw(p)) }
  openStatus(now.id)
}

function stop(reason: typeof conflict.value) {
  conflict.value = reason
  void catchFocus(() => reloadButton.value?.$el)
}

/** Goes to what has to be done before the graph can be used. */
function unfinished() {
  attempted.value = true
  const unreachable = draft.value.statuses.find(s => !reached.value.has(s.id))
  if (unreachable) openStatus(unreachable.id)
  else if (removed.value.some(s => !targets.value[s.id])) void focusError('main')
  else return false
  return true
}
function begin() {
  saved.value = false
  busy.value = true
  notice.value = error.value = names.value = ''
}

/** Stores the draft, also a new one. Says whether that worked. */
async function store() {
  const f = draft.value
  const { data, response } = await api.PUT('/rest/gidora/1/workflow/{id}/draft', { params: { path: { id: f.id } }, body: {
    ...toDraft(f, choices.value, removed.value, targets.value, stored.value),
    // Someone may have renamed the workflow meanwhile. The server knows about that.
    ...(stored.value ? { revision: stored.value.revision } : {}),
    ...(!stored.value || f.version.versionNumber !== base.value.version.versionNumber ? { baseVersion: f.version.versionNumber } : {}),
  } })
  if (response.status === 409) stop('draft.conflict')
  if (!data) return false
  if (stored.value) {
    stored.value = data
    // Dialogs leave proxies in it, which structuredClone refuses.
    base.value = JSON.parse(JSON.stringify(f)) as Flow
  }
  return true
}

async function saveDraft() {
  if (busy.value || !dirty.value) return
  begin()
  try {
    if (await store()) {
      if (stored.value) notice.value = 'draft.saved'
      else {
        leaving.value = true
        emit('go', address.value + '/draft', 'draft.saved')
      }
    } else if (conflict.value !== 'draft.conflict') error.value = t('issue.saveFailed')
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}

async function publish() {
  if (busy.value || conflict.value || !stored.value) return
  if (stale.value) return older.value?.focus()
  if (unfinished()) return
  if (problems.value.length) return repairs.value?.focus()
  begin()
  try {
    if (dirty.value && !await store()) {
      if (!conflict.value) error.value = t('issue.saveFailed')
      return
    }
    const { response, error: reason } = await api.POST('/rest/gidora/1/workflow/{id}/draft/publish', {
      params: { path: { id: props.flow.id } }, body: { revision: stored.value.revision },
    })
    if (response.ok) {
      leaving.value = true
      return emit('go', address.value, 'draft.published')
    }
    if (response.status === 409 || response.status === 404) return stop('draft.changed')
    names.value = missingNames(reason) ?? ''
    error.value = t(names.value ? 'workflow.missing' : 'issue.saveFailed')
    if (names.value) return
    // Something that the draft names can have gone since the page was opened.
    const now = (await readDrafts()).find(d => d.revision === stored.value?.revision)
    if (!now?.problems.length) return
    stored.value = now
    error.value = ''
    await nextTick()
    repairs.value?.focus()
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}

async function discard() {
  if (busy.value || !stored.value) return
  busy.value = true
  discardError.value = ''
  try {
    const { response } = await api.DELETE('/rest/gidora/1/workflow/{id}/draft', { params: { path: { id: props.flow.id }, query: { revision: stored.value.revision } } })
    if (response.ok) {
      discarding.value = false
      leaving.value = true
      emit('go', address.value, 'draft.discarded')
    } else if (response.status === 409 || response.status === 404) {
      discarding.value = false
      stop('draft.conflict')
    } else discardError.value = t('issue.saveFailed')
  } catch {
    discardError.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}

async function save() {
  if (busy.value || !dirty.value || conflict.value || unfinished()) return
  const f = draft.value
  begin()
  const changed = f.statuses.filter(s => {
    const old = choices.value.find(x => x.id === s.id)
    return old && (s.name !== old.name || s.statusCategory !== old.statusCategory)
  })
  let done = false
  try {
    const statuses = f.statuses.filter(s => isNew(s.id)).map(s => ({
      statusReference: s.id, name: s.name, statusCategory: s.statusCategory,
    }))
    const { data, response, error: reason } = await api.POST('/rest/api/3/workflows/update', { body: {
      statuses, workflows: [{ id: f.id, version: f.version, ...definition(f), defaultStatusMappings: migrations(removed.value, targets.value) }],
    } })
    if (response.status === 409) return stop('workflow.conflict')
    if (!data?.workflows?.[0] || !data.statuses) {
      const missing = missingNames(reason)
      names.value = missing ?? wrongAction(reason) ?? ''
      error.value = t(missing ? 'workflow.missing' : names.value ? 'actions.refused' : 'issue.saveFailed')
      return
    }
    // The graph now has real IDs for new statuses and a new version. Keep
    // pending shared edits in the draft if the second request fails.
    done = true
    const actual = statusList(data.statuses)
    remember(actual.filter(s => !changed.some(x => x.id === s.id)))
    base.value = graph(data.workflows[0], actual)
    draft.value = structuredClone(toRaw(base.value))
    targets.value = {}
    attempted.value = false
    if (changed.length) {
      for (const s of changed) applyStatus(s)
      const statuses = changed.map(s => {
        const { name, description = '', statusCategory } = choices.value.find(x => x.id === s.id)!
        return { ...s, seen: { name, description, statusCategory } }
      })
      const result = await api.PUT('/rest/gidora/1/statuses', { body: { statuses } })
      if (result.response.status === 409) return stop('workflow.statusConflict')
      if (!result.response.ok) throw new Error()
      remember(changed)
      base.value = structuredClone(toRaw(draft.value))
    }
    saved.value = true
  } catch {
    error.value = t(done ? 'workflow.partial' : 'issue.saveFailed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <article class="max-w-3xl wrap-anywhere">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/workflows">{{ t('workflow.title') }}</RouterLink>
    <PageHeader plain :title="base.name"><AppButton v-if="!stored" @click="renameDialog?.show()">{{ t('workflow.rename') }}</AppButton></PageHeader>
    <template v-if="stored">
      <p class="font-bold">{{ t('draft.this') }}</p>
      <p>{{ t('draft.by', { person: `\u2068${stored.changedBy.displayName}\u2069`, time: formatTime(stored.changedAt) }) }}</p>
      <RouterLink class="mb-2 inline-flex min-h-11 items-center text-accent underline" :to="address">{{ t('draft.showPublished') }}</RouterLink>
      <div v-if="stale" ref="older" tabindex="-1" class="mb-4 border-s-4 border-accent ps-3">
        <p class="mb-2">{{ t('draft.stale') }}</p>
        <AppButton @click="keep">{{ t('draft.keep') }}</AppButton>
      </div>
      <div v-if="problems.length" ref="repairs" tabindex="-1" class="mb-4 border-s-4 border-accent ps-3">
        <p class="font-bold">{{ t('draft.problems') }}</p>
        <ul class="list-disc ps-5">
          <li v-for="(p, n) in problems" :key="n" class="py-1">
            <p :id="'problem-' + n">{{ describe(p) }}</p>
            <AppButton v-if="p.type === 'statusChanged'" :aria-describedby="'problem-' + n" @click="takeCurrent(p)">{{ t('draft.takeCurrent') }}</AppButton>
            <AppButton v-else-if="p.statusReference" :aria-describedby="'problem-' + n" @click="openStatus(p.statusReference)">{{ t('diagram.toList') }}</AppButton>
            <AppButton v-else :aria-describedby="'problem-' + n" @click="openMove(p.transitionId)">{{ t('workflow.editMove') }}</AppButton>
          </li>
        </ul>
      </div>
    </template>
    <div v-else-if="props.draft" class="mb-4 border-s-4 border-rule ps-3">
      <p>{{ t('draft.exists') }} {{ t('draft.by', { person: `\u2068${props.draft.changedBy.displayName}\u2069`, time: formatTime(props.draft.changedAt) }) }}</p>
      <RouterLink class="inline-flex min-h-11 items-center text-accent underline" :to="address + '/draft'">{{ t('draft.open') }}</RouterLink>
    </div>
    <div :inert="busy">
      <WorkflowDiagram :flow="draft" @status="openStatus" @move="move => moveDialog?.show(move)" />
      <ol class="list-decimal divide-y divide-hair ps-6">
        <li v-for="({ status: s, out, incoming }, i) in rows" :key="s.id" class="py-4">
          <h2 :id="'status-' + s.id" tabindex="-1" class="text-xl tracking-normal normal-case"><bdi>{{ display('status', s.name) }}</bdi></h2>
          <p>{{ t('workflow.category') }} · {{ t(category[s.statusCategory]) }} <strong v-if="initial.toStatusReference === s.id">· <span>{{ t('workflow.start') }}</span></strong></p>
          <p v-if="!reached.has(s.id)" role="alert" class="font-bold text-accent">{{ t('workflow.unreachable') }}</p>
          <p class="my-2"><strong class="me-1">{{ t('workflow.out') }}</strong>
            <template v-for="(dest, j) in out" :key="dest.id">{{ j ? ' · ' : '' }}<bdi>{{ display('status', dest.name) }}</bdi></template>
            <span v-if="!out.length">{{ t('workflow.noMoves') }}</span>
          </p>
          <div class="flex flex-wrap gap-2">
            <AppButton :aria-describedby="'status-' + s.id" @click="statusDialog?.show(s)">{{ t('workflow.editStatus') }}</AppButton>
            <AppButton v-if="initial.toStatusReference !== s.id" :aria-describedby="'status-' + s.id" @click="initial.toStatusReference = s.id; focusStatus(s.id)">{{ t('workflow.makeStart') }}</AppButton>
            <AppButton v-if="i" :aria-describedby="'status-' + s.id" @click="reorder(i, -1)">{{ t('workflow.up') }}</AppButton>
            <AppButton v-if="i + 1 < draft.statuses.length" :aria-describedby="'status-' + s.id" @click="reorder(i, 1)">{{ t('workflow.down') }}</AppButton>
            <AppButton v-if="draft.statuses.length > 1" :aria-describedby="'status-' + s.id" @click="remove(i)">{{ t('workflow.removeStatus') }}</AppButton>
          </div>
          <h3 class="mt-4 font-bold">{{ t('workflow.in') }}</h3>
          <p v-if="!incoming.length">{{ t('workflow.noMoves') }}</p>
          <ul v-else>
            <li v-for="move in incoming" :key="move.id" class="flex flex-wrap items-center gap-2 py-1">
              <div class="min-w-0 grow basis-40"><bdi :id="'move-' + move.id">{{ move.name }}</bdi> ·
                <template v-if="move.type === 'DIRECTED'">
                  {{ t('workflow.sources') }}
                  <template v-for="source in draft.statuses.filter(x => move.links.some(l => l.fromStatusReference === x.id))" :key="source.id"> · <bdi>{{ display('status', source.name) }}</bdi></template>
                </template>
                <template v-else>{{ t(move.type === 'INITIAL' ? 'workflow.start' : 'workflow.any') }}</template>
                <span v-if="move.screenId" class="block text-muted">{{ t('workflow.screen') }} · <bdi>{{ screens.find(s => s.id === move.screenId)?.name }}</bdi></span>
                <span v-if="move.conditions" class="block text-muted">{{ t('workflow.only') }} · {{ rules.tree(move.conditions) }}</span>
                <template v-if="move.actions">
                  <span class="block text-muted">{{ t('actions.title') }}</span>
                  <ol class="list-inside list-decimal text-muted"><li v-for="(action, n) in move.actions" :key="n">{{ does.action(action) }}</li></ol>
                </template>
              </div>
              <AppButton :aria-describedby="'move-' + move.id + ' status-' + s.id" @click="moveDialog?.show(move)">{{ t('workflow.editMove') }}</AppButton>
              <AppButton v-if="move.type !== 'INITIAL'" :aria-describedby="'move-' + move.id + ' status-' + s.id" @click="removeMove(move)">{{ t('workflow.removeMove') }}</AppButton>
            </li>
          </ul>
          <AppButton class="mt-2" :aria-describedby="'status-' + s.id" @click="moveDialog?.show(nextMove(draft, s))">{{ t('workflow.addMove') }}</AppButton>
        </li>
      </ol>
      <AppButton class="mb-4" @click="statusDialog?.show()">{{ t('workflow.addStatus') }}</AppButton>
      <Replacements v-model="targets" :removed="removed" :choices="draft.statuses" :attempted="attempted" />
    </div>
    <p class="mb-2 font-bold">{{ t('workflow.usage', { total: count }) }}</p>
    <p v-if="conflict" role="alert" class="text-accent">{{ t(conflict) }}</p>
    <p v-if="error" role="alert" class="text-accent">{{ error }} <bdi>{{ names }}</bdi></p>
    <p role="status">{{ saved && !dirty ? t('workflow.saved') : notice && !dirty ? t(notice) : '' }}</p>
    <div class="flex flex-wrap gap-2">
      <AppButton v-if="conflict" ref="reloadButton" @click="leaving = true; $emit('reload')">{{ t('workflow.reload') }}</AppButton>
      <AppButton v-else-if="stored" variant="primary" :aria-disabled="busy" @click="publish">{{ t('draft.publish') }}</AppButton>
      <AppButton v-else variant="primary" :aria-disabled="!dirty || busy" @click="save">{{ t('action.save') }}</AppButton>
      <AppButton v-if="stored ? !conflict : !props.draft && conflict !== 'draft.conflict'" :aria-disabled="!dirty || busy" @click="saveDraft">{{ t(stored ? 'draft.save' : 'draft.saveAs') }}</AppButton>
      <AppButton v-if="stored && !conflict" variant="danger" @click="discardError = ''; discarding = true">{{ t('draft.discard') }}</AppButton>
    </div>
    <AppDialog v-model:open="discarding" :title="t('draft.discard')">
      <p>{{ t('draft.discardText') }}</p>
      <p role="alert" class="font-bold text-accent">{{ discardError }}</p>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" @click="discard">{{ t('draft.discard') }}</AppButton>
      </template>
    </AppDialog>
    <RenameDialog ref="renameDialog" v-model:busy="busy" :flow="base" :conflict="conflict" @renamed="renamed" @conflict="stop('workflow.conflict')" @reload="$emit('reload')" />
    <StatusDialog ref="statusDialog" :choices="choices" :statuses="draft.statuses" @apply="applyStatus" />
    <MoveDialog ref="moveDialog" :statuses="draft.statuses" :named="named" :screens="screens" @apply="applyMove" @person="(id, name) => named.people[id] = { name, active: true }"
      @options="(field, options) => { named.fields.find(f => f.key === field)!.options = options }" />
  </article>
</template>
