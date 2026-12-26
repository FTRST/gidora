<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useId, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { catchFocus, focusError } from '../app/focus'
import { choicesOf } from '../fields/fields'
import CustomControl from '../issues/CustomControl.vue'
import type { Option } from '../issues/choices'
import { timeZone, type Draft as Value } from '../issues/customFields'
import PersonPicker from '../permissions/PersonPicker.vue'
import AppButton from '../ui/AppButton.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import IconButton from '../ui/IconButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import {
  asCustom, core, emptyValue, fits, holdsPeople, kindIn, maxActions, needsField, toAction, toDraft, useActionText, type Action, type ActionNames, type What,
} from './actions'

// What a move does besides changing the status.
const props = defineProps<{ names: ActionNames; initial: boolean }>()
const actions = defineModel<Action[]>({ required: true })
/** Whether an action is being added or changed. */
const busy = defineModel<boolean>('busy', { required: true })
const emit = defineEmits<{ person: [id: string, name: string]; options: [field: string, options: NonNullable<ActionNames['fields'][number]['options']>] }>()
const { t, locale } = useI18n()
const text = useActionText(() => props.names)
const hint = useId()
const root = useTemplateRef<HTMLElement>('root')
const what = ref<What | ''>('')
const field = ref('')
const value = ref<Value>('')
/** The person that was just picked. They move to the list of the value. */
const picked = ref('')
const pickedName = ref<string>()
const changing = ref<number>()
const errors = ref<{ what?: string; field?: string; value?: string }>({})
const message = ref('')
const loadFailed = ref(false)

const kind = computed(() => what.value === 'person' ? 'userpicker' : needsField(what.value) ? kindIn(props.names, field.value) : '')
const custom = computed(() => props.names.fields.find((f) => f.key === field.value))
const asked = computed(() => what.value === 'person' || (what.value !== 'clear' && !!field.value))
const people = computed(() => holdsPeople(kind.value))
const loading = computed(() => asked.value && kind.value.endsWith('select') && !custom.value?.options)
const kinds = computed(() => [
  { value: '', label: t('actions.chooseKind') },
  { value: 'person', label: t('actions.person') },
  { value: 'mover', label: t('actions.mover') },
  { value: 'nobody', label: t('actions.nobody') },
  { value: 'replace', label: t('actions.replace') },
  { value: 'append', label: t('actions.append') },
  { value: 'clear', label: t('actions.clear') },
])
const fieldOptions = computed(() => [
  { value: '', label: t('actions.chooseField') },
  ...Object.keys(core).map((key) => ({ key, kind: key, trashed: false })).concat(props.names.fields.map(({ key, kind, trashed }) => ({ key, kind, trashed })))
    .filter((f) => f.key === field.value || (!f.trashed && fits(what.value, f.kind)))
    .map((f) => ({ value: f.key, label: text.field(f.key) })),
])
const valueHint = computed(() => kind.value === 'labels' ? t('issue.labelsHint') : kind.value === 'datetime' ? t('custom.timeZone', { zone: timeZone(value.value) })
  : ['description', 'textarea'].includes(kind.value) ? t('actions.plainText') : undefined)

function chooseWhat(next: string) {
  what.value = next as What | ''
  errors.value = {}
  message.value = ''
  if (!needsField(what.value) || !fits(what.value, kindIn(props.names, field.value))) field.value = ''
  value.value = emptyValue(kind.value)
}
function chooseField(next: string) {
  field.value = next
  errors.value = {}
  value.value = emptyValue(kind.value)
}
watch(value, () => { errors.value = {} })
watch([picked, pickedName], ([id, name]) => {
  if (!id || !name) return
  emit('person', id, name)
  const list = (Array.isArray(value.value) ? value.value : []).filter((o) => o.value !== id)
  value.value = [...(kind.value === 'multiuserpicker' ? list : []), { value: id, label: name }]
  picked.value = ''
})
watch(what, () => { busy.value = !!what.value })
onMounted(() => { busy.value = false })

let latest = 0
async function load() {
  const mine = ++latest
  loadFailed.value = false
  const f = custom.value
  if (!loading.value || !f || f.trashed) return
  try {
    const options = await choicesOf(f.key)
    emit('options', f.key, options)
  } catch {
    if (mine === latest) loadFailed.value = true
  }
}
watch([field, loading], load)

const first = () => root.value?.querySelector<HTMLElement>('[data-new] select')
function reset() {
  what.value = ''
  field.value = picked.value = ''
  value.value = ''
  changing.value = undefined
  errors.value = {}
}

function submit() {
  errors.value = {}
  message.value = ''
  if (!what.value) errors.value.what = t('actions.chooseKind')
  else if (changing.value === undefined && actions.value.length >= maxActions) errors.value.what = t('actions.full', { max: maxActions })
  else if (needsField(what.value) && !field.value) errors.value.field = t('actions.chooseField')
  else {
    const old = changing.value === undefined ? undefined : actions.value[changing.value]
    const { action, error } = toAction({ what: what.value, field: field.value, value: value.value }, props.names, locale.value,
      old?.parameters.field === field.value ? old?.parameters.value : undefined)
    if (action) {
      const added = old === undefined
      actions.value = added ? [...actions.value, action] : actions.value.with(changing.value!, { ...(old.id && { id: old.id }), ...action })
      reset()
      message.value = t(added ? 'actions.added' : 'actions.changed', { action: text.action(action) })
      void catchFocus(first)
      return
    }
    errors.value.value = t(error!)
  }
  void focusError(root.value)
}

async function change(n: number) {
  const draft = toDraft(actions.value[n]!, props.names, text.named)
  changing.value = n
  what.value = draft.what
  field.value = draft.field
  value.value = draft.value
  message.value = ''
  await nextTick()
  errors.value = {}
  first()?.focus()
}
function cancel() {
  const n = changing.value
  reset()
  void catchFocus(() => n === undefined ? first() : root.value?.querySelector<HTMLElement>(`[data-item="${n}"] [data-change]`))
}
function remove(n: number) {
  message.value = t('actions.removed', { action: text.action(actions.value[n]!) })
  actions.value = actions.value.toSpliced(n, 1)
  void catchFocus(first)
}
async function move(n: number, step: number) {
  const list = [...actions.value]
  const [action] = list.splice(n, 1)
  list.splice(n + step, 0, action!)
  actions.value = list
  message.value = t('actions.moved', { action: text.action(action!), position: n + step + 1 })
  await nextTick()
  // Focus follows the action. At either end, only the other direction is left.
  const item = root.value?.querySelector(`[data-item="${n + step}"]`)
  const button = item?.querySelector<HTMLElement>(step < 0 ? '[data-up]' : '[data-down]') ?? item?.querySelector<HTMLElement>('button')
  button?.focus()
}

/** Refuses to go on while an action isn't in the list yet. */
function unfinished() {
  if (!what.value) return false
  errors.value = { what: t(changing.value === undefined ? 'actions.pending' : 'actions.pendingChange') }
  return true
}
defineExpose({ unfinished })
</script>

<template>
  <fieldset ref="root" class="mt-4 min-w-0 wrap-anywhere" :aria-describedby="hint">
    <legend class="font-bold">{{ t('actions.title') }}</legend>
    <p :id="hint" class="mb-3 text-sm text-muted">{{ t(initial ? 'actions.startHint' : 'actions.hint') }} {{ t('actions.access') }}</p>
    <ol v-if="actions.length" class="mb-3 border-b border-hair">
      <li v-for="(action, n) in actions" :key="n" :data-item="n" class="flex flex-wrap items-center gap-x-2 border-t border-hair py-1" :aria-current="changing === n || undefined">
        <span class="min-w-40 grow basis-40">{{ n + 1 }}. {{ text.action(action) }}</span>
        <span v-if="changing === undefined" class="ms-auto flex">
          <IconButton v-if="n" data-up icon="up" :label="t('actions.up', { action: text.action(action) })" @click="move(n, -1)" />
          <IconButton v-if="n + 1 < actions.length" data-down icon="down" :label="t('actions.down', { action: text.action(action) })" @click="move(n, 1)" />
          <IconButton data-change icon="edit" :label="t('actions.edit', { action: text.action(action) })" @click="change(n)" />
          <IconButton icon="close" :label="t('actions.remove', { action: text.action(action) })" @click="remove(n)" />
        </span>
      </li>
    </ol>
    <div data-new>
      <FormRow>
        <FormField :label="t(changing === undefined ? 'actions.new' : 'actions.change')" :error="errors.what"><SelectInput :model-value="what" :options="kinds" @update:model-value="chooseWhat" /></FormField>
        <FormField v-if="needsField(what)" :label="t('actions.field')" :error="errors.field"><SelectInput :model-value="field" dir="auto" :options="fieldOptions" @update:model-value="chooseField" /></FormField>
      </FormRow>
      <template v-if="asked">
        <template v-if="people">
          <FormRow><PersonPicker v-model="picked" v-model:name="pickedName" :error="errors.value" /></FormRow>
          <ul v-if="Array.isArray(value) && value.length" class="mb-3">
            <li v-for="p in (value as Option[])" :key="p.value" class="flex items-center gap-2">
              <bdi class="min-w-0 grow">{{ p.label }}</bdi>
              <IconButton icon="close" :label="t('custom.remove', { name: p.label })" @click="value = (value as Option[]).filter((o) => o !== p); catchFocus(first)" />
            </li>
          </ul>
        </template>
        <div v-else-if="loadFailed" role="alert" class="mb-3">
          <p>{{ t('issue.loadChoicesFailed') }}</p>
          <AppButton @click="load">{{ t('error.retry') }}</AppButton>
        </div>
        <LoadingSpinner v-else-if="loading && !custom?.trashed" />
        <FormField v-else :key="field" :label="t('actions.value')" :hint="valueHint" :error="errors.value">
          <SelectInput v-if="kind === 'priority'" :model-value="value as string" :options="[{ value: '', label: t('actions.choosePriority') }, ...names.priorities.map((p) => ({ value: p.id, label: text.priority(p.id) }))]" @update:model-value="value = $event" />
          <TextArea v-else-if="kind === 'description' || kind === 'textarea'" :model-value="value as string" @update:model-value="value = $event" />
          <CustomControl v-else-if="custom" v-model="value" :field="asCustom(custom, ` (${t('fields.disabled')})`)" :members="[]" />
          <TextInput v-else :model-value="value as string" :type="kind === 'duedate' ? 'date' : 'text'" dir="auto" autocomplete="off" @update:model-value="value = $event" />
        </FormField>
      </template>
      <FormRow>
        <FormActions>
          <AppButton @click="submit">{{ t(changing === undefined ? 'actions.add' : 'actions.apply') }}</AppButton>
          <AppButton v-if="what" @click="cancel">{{ t(changing === undefined ? 'actions.discard' : 'actions.keep') }}</AppButton>
        </FormActions>
      </FormRow>
    </div>
    <p role="status" class="text-sm">{{ message }}</p>
  </fieldset>
</template>
