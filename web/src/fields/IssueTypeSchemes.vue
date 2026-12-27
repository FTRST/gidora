<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { levels } from '../issues/levels'
import { useNames } from '../issues/names'
import TypeName from '../issues/TypeName.vue'
import { trashed } from '../projects/trash'
import TrashNotice from '../projects/TrashNotice.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { failure } from './fields'
import TypesInTheWay from './TypesInTheWay.vue'

// Which types projects offer, in which order. Everything apart from names is saved at once.
type Scheme = Schemas['IssueTypeSchemeInUse']
const props = defineProps<{ types: Schemas['IssueTypeInUse'][]; schemes: Scheme[]; load: () => Promise<void> }>()
const { t } = useI18n()
const names = useNames()
const path = '/rest/api/3/issuetypescheme'
const one = `${path}/{issueTypeSchemeId}` as const
const list = `${one}/issuetype` as const

const typesOf = (s: Scheme) => s.issueTypeIds.map((id) => props.types.find((x) => x.id === id)!)
/** Types whose issues need no parent. A scheme has to have one, and its default is one. */
const alone = (all: Scheme['issueTypeIds']) => all.filter((id) => props.types.find((x) => x.id === id)?.hierarchyLevel !== levels.subtask)
const usual = (s: Scheme) => s.defaultIssueTypeId ?? alone(s.issueTypeIds)[0]
const others = (s: Scheme) => props.types.filter((x) => !s.issueTypeIds.includes(x.id)).map((x) => ({ value: x.id, label: names('type', x.name) }))
/** The scheme that gets another type, and the type. */
const target = ref<Scheme>()
const adding = ref(false)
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

/** Sends a change and reads everything again. Returns what is wrong with fields. */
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
      // The browser takes the focus from a button that moves with its entry.
      if (scheme && button instanceof HTMLElement && button.isConnected) button.focus()
      return {}
    }
    const refused = (error as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    if (refused.name || refused.description) return refused
    const trash = trashed(error)
    const count = Number(refused.issues ?? 0)
    problem.value = { scheme, trash, count, jql, error: trash || count ? '' : failure(response.status) }
  } catch {
    problem.value = { scheme, trash: '', count: 0, jql, error: 'issue.saveFailed' }
  } finally {
    busy = false
  }
}

const at = (s: Scheme) => ({ path: { issueTypeSchemeId: Number(s.id) } })
const toEntry = (s: Scheme, id = '') => catchFocus(() => document.getElementById(`scheme-${s.id}-${id}`) ?? document.getElementById('scheme-' + s.id))
async function move(s: Scheme, i: number, by: -1 | 1) {
  const id = s.issueTypeIds[i]!
  const after = s.issueTypeIds[by < 0 ? i - 2 : i + 1]
  await change(() => api.PUT(`${list}/move`, { params: at(s), body: { issueTypeIds: [id], ...(after ? { after } : { position: 'First' as const }) } }), s.id)
  void toEntry(s, id)
}
async function makeDefault(s: Scheme, id: string) {
  await change(() => api.PUT(one, { params: at(s), body: { defaultIssueTypeId: id } }), s.id)
  void toEntry(s, id)
}
async function take(s: Scheme, id: string) {
  const jql = `type = ${id} AND project in (${s.projects.map((p) => p.key).join(', ')})`
  await change(() => api.DELETE(`${list}/{issueTypeId}`, { params: { path: { ...at(s).path, issueTypeId: Number(id) } } }), s.id, jql)
  void toEntry(s, id)
}
function startAdding(s: Scheme) {
  if (busy) return
  clear()
  target.value = s
  added.value = addError.value = ''
  adding.value = true
}
async function add() {
  const s = target.value!
  const id = added.value
  addError.value = id ? '' : t('issue.typeMissing')
  if (!id) return focusError('#scheme-type-form')
  if (!await change(() => api.PUT(list, { params: at(s), body: { issueTypeIds: [id] } }))) return
  adding.value = false
  // The button goes away with the last type.
  void toEntry(s, id)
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
  if (!chosen.value && !alone(picked.value).length) found.types = t('types.needsStandard')
  return found
}
async function submit() {
  if (busy) return
  const scheme = chosen.value
  errors.value = removing.value ? {} : wrong()
  if (Object.keys(errors.value).length) return focusError('#type-scheme-form')
  const body = { name: name.value.trim(), description: description.value.trim() }
  const refused = await change(() => removing.value ? api.DELETE(one, { params: at(scheme!) })
    : scheme ? api.PUT(one, { params: at(scheme), body })
    // In the order of the list, whatever the order of the clicks was.
    : api.POST(path, { body: { ...body, issueTypeIds: props.types.map((x) => x.id).filter((id) => picked.value.includes(id)) } }))
  if (!refused) return
  if (refused.name) errors.value.name = t('types.schemeInvalid')
  if (refused.description) errors.value.description = t('types.schemeTooLong')
  if (Object.keys(errors.value).length) return focusError('#type-scheme-form')
  open.value = false
  void catchFocus(() => document.getElementById('scheme-' + scheme?.id) ?? document.getElementById('type-schemes'))
}
</script>

<template>
  <section class="mt-8" aria-labelledby="type-schemes">
    <h2 id="type-schemes" tabindex="-1" class="text-xl">{{ t('types.schemes') }}</h2>
    <p class="mb-4 max-w-prose">{{ t('types.schemesExplanation') }}</p>
    <AppButton @click="start()">{{ t('schemes.add') }}</AppButton>
    <section v-for="s in schemes" :key="s.id" class="mt-4 border-t border-hair pt-4" :aria-labelledby="'scheme-' + s.id">
      <h3 :id="'scheme-' + s.id" tabindex="-1" class="text-lg"><bdi>{{ s.name }}</bdi></h3>
      <p v-if="s.isDefault" class="text-muted">{{ t('schemes.default') }}</p>
      <p v-if="s.description" class="whitespace-pre-wrap"><bdi>{{ s.description }}</bdi></p>
      <details v-if="s.projects.length">
        <summary class="min-h-11 cursor-pointer py-2.5">{{ t('schemes.projects', { count: s.projects.length }) }}</summary>
        <ul>
          <li v-for="p in s.projects" :key="p.id"><RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="'/projects/' + p.key"><bdi>{{ p.name }}</bdi></RouterLink></li>
        </ul>
      </details>
      <p v-else class="text-muted">{{ t('schemes.projects', { count: 0 }) }}</p>
      <div class="my-2 flex flex-wrap gap-2">
        <AppButton :aria-describedby="'scheme-' + s.id" @click="start(s)">{{ t('schemes.edit') }}</AppButton>
        <AppButton v-if="!s.isDefault && !s.projects.length" :aria-describedby="'scheme-' + s.id" @click="start(s, true)">{{ t('schemes.delete') }}</AppButton>
      </div>
      <ol class="mb-4">
        <li v-for="(type, i) in typesOf(s)" :key="type.id" class="border-t border-hair py-2 ps-4">
          <TypeName :id="`scheme-${s.id}-${type.id}`" tabindex="-1" class="font-bold" :type="type" />
          <span v-if="usual(s) === type.id"> · {{ t('resolution.default') }}</span>
          <div class="mt-1 flex flex-wrap gap-2">
            <AppButton v-if="usual(s) !== type.id && alone([type.id]).length" :aria-describedby="`scheme-${s.id}-${type.id}`" @click="makeDefault(s, type.id)">{{ t('resolution.makeDefault') }}</AppButton>
            <AppButton v-if="i" :aria-describedby="`scheme-${s.id}-${type.id}`" @click="move(s, i, -1)">{{ t('fields.up') }}</AppButton>
            <AppButton v-if="i + 1 < s.issueTypeIds.length" :aria-describedby="`scheme-${s.id}-${type.id}`" @click="move(s, i, 1)">{{ t('fields.down') }}</AppButton>
            <AppButton v-if="alone(s.issueTypeIds).some((id) => id !== type.id)" :aria-describedby="`scheme-${s.id}-${type.id}`" @click="take(s, type.id)">{{ t('types.take') }}</AppButton>
          </div>
        </li>
      </ol>
      <template v-if="problem.scheme === s.id">
        <p role="alert" class="text-accent">{{ problem.error && t(problem.error) }}</p>
        <TypesInTheWay :count="problem.count" :jql="problem.jql" />
        <TrashNotice :projects="problem.trash" />
      </template>
      <AppButton v-if="others(s).length" :aria-describedby="'scheme-' + s.id" @click="startAdding(s)">{{ t('types.give') }}</AppButton>
    </section>
    <AppDialog v-model:open="adding" :title="t('types.give')" :dirty="!!added">
      <form v-if="adding && target" id="scheme-type-form" class="wrap-anywhere" novalidate @submit.prevent="add">
        <p class="mb-3 font-bold"><bdi>{{ target.name }}</bdi></p>
        <FormField :label="t('issue.type')" :error="addError"><SelectInput v-model="added" :options="[{ value: '', label: t('issue.typeMissing') }, ...others(target)]" /></FormField>
        <p role="alert" class="text-accent">{{ problem.error && t(problem.error) }}</p>
        <TrashNotice :projects="problem.trash" />
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="scheme-type-form" variant="primary">{{ t('types.give') }}</AppButton>
      </template>
    </AppDialog>
    <AppDialog v-model:open="open" :title="t(removing ? 'schemes.delete' : chosen ? 'schemes.edit' : 'schemes.add')" :dirty="dirty">
      <form v-if="open" id="type-scheme-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
        <p v-if="removing"><bdi class="font-bold">{{ chosen?.name }}</bdi></p>
        <template v-else>
          <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
          <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="description" /></FormField>
          <fieldset v-if="!chosen">
            <legend class="font-bold">{{ t('fields.types') }} *</legend>
            <CheckBox v-for="type in types" :key="type.id" :label="type.name" :model-value="picked.includes(type.id)" @update:model-value="pick(type.id, $event)"><TypeName :type="type" /></CheckBox>
            <p role="alert" class="font-bold text-accent">{{ errors.types }}</p>
          </fieldset>
        </template>
        <template v-if="!problem.scheme">
          <p role="alert" class="text-accent">{{ problem.error && t(problem.error) }}</p>
          <TrashNotice :projects="problem.trash" />
        </template>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="type-scheme-form" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
