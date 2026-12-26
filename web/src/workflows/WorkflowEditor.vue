<script setup lang="ts">
import { computed, ref, toRaw, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { pageTitle } from '../app/title'
import { useUnsaved } from '../app/unsaved'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import PageHeader from '../ui/PageHeader.vue'
import { useActionText, type ActionNames } from './actions'
import { statusList } from './catalog'
import { definition, destinations, graph, migrations, missingNames, nextMove, reachable, wrongAction, type Flow, type Move, type Status } from './graph'
import MoveDialog from './MoveDialog.vue'
import RenameDialog from './RenameDialog.vue'
import Replacements from './Replacements.vue'
import { useRuleText, type Named } from './rules'
import StatusDialog from './StatusDialog.vue'

const props = defineProps<{ flow: Flow; choices: Status[]; screens: { id: string; name: string }[]; named: Named & ActionNames; count: number }>()
defineEmits<{ reload: [] }>()
const { t } = useI18n()
const display = useNames()
const named = ref({ ...props.named, people: { ...props.named.people }, fields: props.named.fields.map(f => ({ ...f })) })
const rules = useRuleText(() => named.value)
const does = useActionText(() => named.value)
const category = { TODO: 'name.toDo', IN_PROGRESS: 'name.inProgress', DONE: 'name.done' }
const base = ref(props.flow)
const draft = ref(structuredClone(toRaw(props.flow)))
/** Statuses as the person saw them. A shared edit that isn't saved yet is compared with these. */
const choices = ref([...props.choices])
remember(props.flow.statuses)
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
const removed = computed(() => base.value.statuses.filter(s => !draft.value.statuses.some(x => x.id === s.id)))
const targets = ref<Record<string, string>>({})
const attempted = ref(false)
const dirty = computed(() => JSON.stringify(base.value) !== JSON.stringify(draft.value))
useUnsaved(() => dirty.value)
const busy = ref(false)
const conflict = ref<'' | 'workflow.conflict' | 'workflow.statusConflict'>('')
const saved = ref(false)
const reloadButton = useTemplateRef('reloadButton')
const error = ref('')
const names = ref('')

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

function stop(reason: typeof conflict.value) {
  conflict.value = reason
  void catchFocus(() => reloadButton.value?.$el)
}

async function save() {
  if (busy.value || !dirty.value || conflict.value) return
  attempted.value = true
  const f = draft.value
  const unreachable = f.statuses.find(s => !reached.value.has(s.id))
  if (unreachable) return document.getElementById('status-' + unreachable.id)?.focus()
  if (removed.value.some(s => !targets.value[s.id])) return focusError('main')
  saved.value = false
  busy.value = true
  error.value = names.value = ''
  const changed = f.statuses.filter(s => {
    const old = choices.value.find(x => x.id === s.id)
    return old && (s.name !== old.name || s.statusCategory !== old.statusCategory)
  })
  let published = false
  try {
    const statuses = f.statuses.filter(s => s.id.startsWith('new-')).map(s => ({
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
    published = true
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
    error.value = t(published ? 'workflow.partial' : 'issue.saveFailed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <article class="max-w-3xl wrap-anywhere">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/workflows">{{ t('workflow.title') }}</RouterLink>
    <PageHeader plain :title="base.name"><AppButton @click="renameDialog?.show()">{{ t('workflow.rename') }}</AppButton></PageHeader>
    <div :inert="busy">
      <ol class="list-decimal divide-y divide-hair ps-6">
        <li v-for="({ status: s, out, incoming }, i) in rows" :key="s.id" class="py-4">
          <h2 :id="'status-' + s.id" tabindex="-1" class="text-xl tracking-normal normal-case"><bdi>{{ display('status', s.name) }}</bdi></h2>
          <p>{{ t('workflow.category') }} · {{ t(category[s.statusCategory]) }} <strong v-if="initial.toStatusReference === s.id">· <span>{{ t('workflow.start') }}</span></strong></p>
          <p v-if="!reached.has(s.id)" role="alert" class="font-bold text-accent">{{ t('workflow.unreachable') }}</p>
          <p class="my-2"><strong class="me-1">{{ t('workflow.out') }}</strong>
            <template v-for="(dest, j) in out" :key="dest.id">{{ j ? ' · ' : '' }}<bdi>{{ display('status', dest.name) }}</bdi></template>
            <span v-if="!out.length">{{ t('issue.none') }}</span>
          </p>
          <div class="flex flex-wrap gap-2">
            <AppButton :aria-describedby="'status-' + s.id" @click="statusDialog?.show(s)">{{ t('workflow.editStatus') }}</AppButton>
            <AppButton v-if="initial.toStatusReference !== s.id" :aria-describedby="'status-' + s.id" @click="initial.toStatusReference = s.id; focusStatus(s.id)">{{ t('workflow.makeStart') }}</AppButton>
            <AppButton v-if="i" :aria-describedby="'status-' + s.id" @click="reorder(i, -1)">{{ t('workflow.up') }}</AppButton>
            <AppButton v-if="i + 1 < draft.statuses.length" :aria-describedby="'status-' + s.id" @click="reorder(i, 1)">{{ t('workflow.down') }}</AppButton>
            <AppButton v-if="draft.statuses.length > 1" :aria-describedby="'status-' + s.id" @click="remove(i)">{{ t('workflow.removeStatus') }}</AppButton>
          </div>
          <h3 class="mt-4 font-bold">{{ t('workflow.in') }}</h3>
          <p v-if="!incoming.length">{{ t('issue.none') }}</p>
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
    <p role="status">{{ saved && !dirty ? t('workflow.saved') : '' }}</p>
    <AppButton v-if="conflict" ref="reloadButton" @click="$emit('reload')">{{ t('workflow.reload') }}</AppButton>
    <AppButton v-else variant="primary" :aria-disabled="!dirty || busy" @click="save">{{ t('action.save') }}</AppButton>
    <RenameDialog ref="renameDialog" v-model:busy="busy" :flow="base" :conflict="conflict" @renamed="renamed" @conflict="stop('workflow.conflict')" @reload="$emit('reload')" />
    <StatusDialog ref="statusDialog" :choices="choices" :statuses="draft.statuses" @apply="applyStatus" />
    <MoveDialog ref="moveDialog" :statuses="draft.statuses" :named="named" :screens="screens" @apply="applyMove" @person="(id, name) => named.people[id] = { name, active: true }"
      @options="(field, options) => { named.fields.find(f => f.key === field)!.options = options }" />
  </article>
</template>
