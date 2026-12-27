<script setup lang="ts">
import { collator } from '../i18n'
import { computed, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useNames } from '../issues/names'
import PriorityName from '../issues/PriorityName.vue'
import { trashed } from '../projects/trash'
import TrashNotice from '../projects/TrashNotice.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { failure } from './fields'
import PrioritiesInTheWay from './PrioritiesInTheWay.vue'

// Which priorities projects offer, in which order, and which one new issues start with.
// The order is one for all schemes, changed by moving priorities here or on the priorities page.
type Priority = Schemas['PriorityInUse']
type Scheme = Schemas['PrioritySchemeInUse']
const props = defineProps<{ priorities: Priority[]; schemes: Scheme[]; load: () => Promise<void> }>()
const { t } = useI18n()
const names = useNames()
const path = '/rest/api/3/priorityscheme'
const one = `${path}/{schemeId}` as const

const prioritiesOf = (s: Scheme) => s.priorityIds.map((id) => props.priorities.find((x) => x.id === id)!).filter(Boolean)
/** A scheme starts with its default, or its first priority. */
const usual = (s: Scheme) => s.defaultPriorityId ?? prioritiesOf(s)[0]?.id
const others = (s: Scheme) => props.priorities.filter((x) => !s.priorityIds.includes(x.id)).map((x) => ({ value: x.id, label: names('priority', x.name) }))
const allProjects = computed(() => {
  const seen = new Map<string, { id: string; key: string; name: string }>()
  for (const s of props.schemes) for (const p of s.projects) seen.set(p.id, p)
  return [...seen.values()].sort((a, b) => collator.value.compare(a.key, b.key))
})
const othersProjects = (s: Scheme) => allProjects.value.filter((p) => !s.projects.some((x) => x.id === p.id)).map((p) => ({ value: p.id, label: `${p.key} ${p.name}` }))
/** The scheme that gets another priority or project, and which one. */
const target = ref<Scheme>()
const adding = ref(false)
const addingWhat = ref<'priority' | 'project'>('priority')
const addLabel = computed(() => t(addingWhat.value === 'priority' ? 'types.give' : 'priorities.addProject'))
const added = ref('')
const addError = ref('')

const open = ref(false)
const removing = ref(false)
const chosen = ref<Scheme>()
const name = ref('')
const description = ref('')
const picked = ref<string[]>([])
const dirty = computed(() => !removing.value && (name.value !== (chosen.value?.name ?? '') || description.value !== (chosen.value?.description ?? '') || picked.value.length > 0))
const errors = ref<Record<string, string>>({})

/** Why the last change failed, and for which scheme. Without one, it's in the dialog. */
const problem = ref({ scheme: '', error: '', trash: '', count: 0, jql: '' })
const clear = () => { problem.value = { scheme: '', error: '', trash: '', count: 0, jql: '' } }
let busy = false

async function change(send: () => Promise<{ response: Response; error?: unknown }>, scheme = '', jql = '') {
  if (busy) return
  busy = true
  clear()
  const button = document.activeElement
  try {
    const { response, error } = await send()
    if (response.ok) {
      await props.load()
      await nextTick()
      if (scheme && button instanceof HTMLElement && button.isConnected) button.focus()
      return {}
    }
    const refused = (error as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    if (refused.name || refused.description || refused.priorities) return refused
    const trash = trashed(error)
    const count = Number(refused.issues ?? 0)
    problem.value = { scheme, trash, count, jql, error: trash || count ? '' : failure(response.status) }
  } catch {
    problem.value = { scheme, trash: '', count: 0, jql, error: 'issue.saveFailed' }
  } finally {
    busy = false
  }
}

const at = (s: Scheme) => ({ path: { schemeId: Number(s.id) } })
const toEntry = (s: Scheme, id = '') => catchFocus(() => document.getElementById(`scheme-${s.id}-${id}`) ?? document.getElementById('scheme-' + s.id))
async function move(s: Scheme, i: number, by: -1 | 1) {
  const id = s.priorityIds[i]!
  const after = s.priorityIds[by < 0 ? i - 2 : i + 1]
  await change(() => api.PUT('/rest/api/3/priority/move', { body: { ids: [id], ...(after ? { after } : { position: 'First' as const }) } }), s.id)
  void toEntry(s, id)
}
async function makeDefault(s: Scheme, id: string) {
  await change(() => api.PUT(one, { params: at(s), body: { defaultPriorityId: Number(id) } }), s.id)
  void toEntry(s, id)
}
async function take(s: Scheme, id: string) {
  const keys = s.projects.map((p) => p.key).join(', ')
  const jql = keys ? `priority = ${id} AND project in (${keys})` : `priority = ${id}`
  await change(() => api.PUT(one, { params: at(s), body: { priorities: { remove: { ids: [Number(id)] } } } }), s.id, jql)
  void toEntry(s, id)
}
function startAdding(s: Scheme, what: 'priority' | 'project') {
  if (busy) return
  clear()
  target.value = s
  addingWhat.value = what
  added.value = addError.value = ''
  adding.value = true
}
async function add() {
  const s = target.value!
  const id = added.value
  const isPriority = addingWhat.value === 'priority'
  addError.value = id ? '' : t(isPriority ? 'actions.choosePriority' : 'projectNotify.choose')
  if (!id) return focusError('#scheme-add-form')
  const project = isPriority ? undefined : allProjects.value.find((p) => p.id === id)
  const jql = project ? `project = ${project.key} AND priority not in (${s.priorityIds.join(', ')})` : ''
  const ids = { add: { ids: [Number(id)] } }
  const refused = await change(() => api.PUT(one, { params: at(s), body: isPriority ? { priorities: ids } : { projects: ids } }), '', jql)
  if (!refused) return
  if (Object.keys(refused).length) {
    problem.value.error = 'issue.saveFailed'
    return
  }
  adding.value = false
  // The button goes away with the last entry.
  void catchFocus(() => document.getElementById(`scheme-${s.id}-${isPriority ? '' : 'project-'}${id}`))
}
async function removeProject(s: Scheme, project: Scheme['projects'][number]) {
  const usualScheme = props.schemes.find((x) => x.isDefault)
  const jql = `project = ${project.key} AND priority not in (${(usualScheme?.priorityIds ?? []).join(', ')})`
  await change(() => api.PUT(one, { params: at(s), body: { projects: { remove: { ids: [Number(project.id)] } } } }), s.id, jql)
}

function start(scheme?: Scheme, remove = false) {
  if (busy) return
  clear()
  errors.value = {}
  chosen.value = scheme
  removing.value = remove
  name.value = scheme?.name ?? ''
  description.value = scheme?.description ?? ''
  picked.value = []
  open.value = true
}
function pick(id: string, on: boolean) {
  picked.value = on ? [...picked.value, id] : picked.value.filter((x) => x !== id)
}
function wrong() {
  const found: Record<string, string> = {}
  const text = name.value.trim()
  if (!text || [...text].length > 255 || props.schemes.some((s) => s.id !== chosen.value?.id && s.name.toLowerCase() === text.toLowerCase())) found.name = t('types.schemeInvalid')
  if ([...description.value.trim()].length > 4000) found.description = t('types.schemeTooLong')
  if (!chosen.value && !picked.value.length) found.priorities = t('priorities.needsOne')
  return found
}
async function submit() {
  if (busy) return
  const scheme = chosen.value
  errors.value = removing.value ? {} : wrong()
  if (Object.keys(errors.value).length) return focusError('#priority-scheme-form')
  const body = { name: name.value.trim(), description: description.value.trim() }
  const defaultId = props.priorities.find((p) => picked.value.includes(p.id))?.id
  const refused = await change(() => removing.value ? api.DELETE(one, { params: at(scheme!) })
    : scheme ? api.PUT(one, { params: at(scheme), body })
      : api.POST(path, { body: { ...body, priorityIds: props.priorities.filter((p) => picked.value.includes(p.id)).map((p) => Number(p.id)), defaultPriorityId: Number(defaultId) } }))
  if (!refused) return
  if (refused.name) errors.value.name = t('types.schemeInvalid')
  if (refused.description) errors.value.description = t('types.schemeTooLong')
  if (refused.priorities) errors.value.priorities = t('priorities.needsOne')
  if (Object.keys(errors.value).length) return focusError('#priority-scheme-form')
  open.value = false
  void catchFocus(() => document.getElementById('scheme-' + scheme?.id) ?? document.querySelector('main h1'))
}
</script>

<template>
  <section>
    <p class="mb-4 max-w-prose">{{ t('priorities.schemesExplanation') }}</p>
    <p class="mb-4 max-w-prose text-muted">{{ t('priorities.orderShared') }}</p>
    <AppButton @click="start()">{{ t('schemes.add') }}</AppButton>
    <section v-for="s in schemes" :key="s.id" class="mt-4 border-t border-hair pt-4" :aria-labelledby="'scheme-' + s.id">
      <h2 :id="'scheme-' + s.id" tabindex="-1" class="text-lg"><bdi>{{ s.name }}</bdi></h2>
      <p v-if="s.isDefault" class="text-muted">{{ t('schemes.default') }}</p>
      <p v-if="s.description" class="whitespace-pre-wrap"><bdi>{{ s.description }}</bdi></p>
      <p v-if="!s.projects.length" class="text-muted">{{ t('schemes.projects', { count: 0 }) }}</p>
      <template v-else>
        <p class="text-muted">{{ t('schemes.projects', { count: s.projects.length }) }}</p>
        <ul class="mb-2">
          <li v-for="p in s.projects" :key="p.id" :id="`scheme-${s.id}-project-${p.id}`" tabindex="-1" class="flex flex-wrap items-center gap-2">
            <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="'/projects/' + p.key"><bdi>{{ p.name }}</bdi></RouterLink>
            <AppButton v-if="!s.isDefault" :aria-describedby="`scheme-${s.id}-project-${p.id}`" @click="removeProject(s, p)">{{ t('priorities.removeProject') }}</AppButton>
          </li>
        </ul>
      </template>
      <div class="my-2 flex flex-wrap gap-2">
        <AppButton :aria-describedby="'scheme-' + s.id" @click="start(s)">{{ t('schemes.edit') }}</AppButton>
        <AppButton v-if="!s.isDefault && !s.projects.length" :aria-describedby="'scheme-' + s.id" @click="start(s, true)">{{ t('schemes.delete') }}</AppButton>
      </div>
      <ol class="mb-4">
        <li v-for="(priority, i) in prioritiesOf(s)" :key="priority.id" class="border-t border-hair py-2 ps-4">
          <PriorityName :id="`scheme-${s.id}-${priority.id}`" tabindex="-1" class="font-bold" :priority="priority" />
          <span v-if="usual(s) === priority.id"> · {{ t('priorities.defaultPriority') }}</span>
          <div class="mt-1 flex flex-wrap gap-2">
            <AppButton v-if="usual(s) !== priority.id" :aria-describedby="`scheme-${s.id}-${priority.id}`" @click="makeDefault(s, priority.id)">{{ t('resolution.makeDefault') }}</AppButton>
            <AppButton v-if="i" :aria-describedby="`scheme-${s.id}-${priority.id}`" @click="move(s, i, -1)">{{ t('fields.up') }}</AppButton>
            <AppButton v-if="i + 1 < s.priorityIds.length" :aria-describedby="`scheme-${s.id}-${priority.id}`" @click="move(s, i, 1)">{{ t('fields.down') }}</AppButton>
            <AppButton v-if="prioritiesOf(s).length > 1" :aria-describedby="`scheme-${s.id}-${priority.id}`" @click="take(s, priority.id)">{{ t('types.take') }}</AppButton>
          </div>
        </li>
      </ol>
      <template v-if="problem.scheme === s.id">
        <p role="alert" class="text-accent">{{ problem.error && t(problem.error) }}</p>
        <PrioritiesInTheWay :count="problem.count" :jql="problem.jql" />
        <TrashNotice :projects="problem.trash" />
      </template>
      <div class="flex flex-wrap gap-2">
        <AppButton v-if="others(s).length" :aria-describedby="'scheme-' + s.id" @click="startAdding(s, 'priority')">{{ t('types.give') }}</AppButton>
        <AppButton v-if="othersProjects(s).length" :aria-describedby="'scheme-' + s.id" @click="startAdding(s, 'project')">{{ t('priorities.addProject') }}</AppButton>
      </div>
    </section>
    <AppDialog v-model:open="adding" :title="addLabel" :dirty="!!added">
      <form v-if="adding && target" id="scheme-add-form" class="wrap-anywhere" novalidate @submit.prevent="add">
        <p class="mb-3 font-bold"><bdi>{{ target.name }}</bdi></p>
        <FormField v-if="addingWhat === 'priority'" :label="t('issue.priority')" :error="addError"><SelectInput v-model="added" :options="[{ value: '', label: t('actions.choosePriority') }, ...others(target)]" /></FormField>
        <FormField v-else :label="t('issue.project')" :error="addError"><SearchInput v-model="added" :options="othersProjects(target)" /></FormField>
        <p role="alert" class="text-accent">{{ problem.error && t(problem.error) }}</p>
        <PrioritiesInTheWay :count="problem.count" :jql="problem.jql" />
        <TrashNotice :projects="problem.trash" />
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="scheme-add-form" variant="primary">{{ addLabel }}</AppButton>
      </template>
    </AppDialog>
    <AppDialog v-model:open="open" :title="t(removing ? 'schemes.delete' : chosen ? 'schemes.edit' : 'schemes.add')" :dirty="dirty">
      <form v-if="open" id="priority-scheme-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
        <p v-if="removing"><bdi class="font-bold">{{ chosen?.name }}</bdi></p>
        <template v-else>
          <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
          <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="description" /></FormField>
          <fieldset v-if="!chosen">
            <legend class="font-bold">{{ t('fields.priorities') }} *</legend>
            <CheckBox v-for="priority in priorities" :key="priority.id" :label="names('priority', priority.name)" :model-value="picked.includes(priority.id)" @update:model-value="pick(priority.id, $event)"><PriorityName :priority="priority" /></CheckBox>
            <p role="alert" class="font-bold text-accent">{{ errors.priorities }}</p>
          </fieldset>
        </template>
        <template v-if="!problem.scheme">
          <p role="alert" class="text-accent">{{ problem.error && t(problem.error) }}</p>
          <TrashNotice :projects="problem.trash" />
        </template>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="priority-scheme-form" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
