<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { focusError } from '../app/focus'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import { isNew, type Status } from './graph'

const props = defineProps<{ choices: Status[]; statuses: Status[] }>()
const emit = defineEmits<{ apply: [status: Status] }>()
const { t } = useI18n()
const display = useNames()
const open = ref(false)
const original = ref<Status>()
const name = ref('')
const before = ref('')
const category = ref<Status['statusCategory']>('TODO')
const selected = ref('')
const error = ref('')
const available = computed(() => props.choices.filter(s => !props.statuses.some(x => x.id === s.id)))
const options = computed(() => [{ value: '', label: t('workflow.new') }, ...available.value.map(s => ({ value: s.id, label: display('status', s.name) }))])
const categories = computed(() => [
  { value: 'TODO', label: t('name.toDo') },
  { value: 'IN_PROGRESS', label: t('name.inProgress') },
  { value: 'DONE', label: t('name.done') },
])
const dirty = computed(() => !!selected.value || name.value !== before.value || category.value !== (original.value?.statusCategory ?? 'TODO'))

function show(status?: Status) {
  original.value = status
  name.value = before.value = display('status', status?.name)
  category.value = status?.statusCategory ?? 'TODO'
  error.value = selected.value = ''
  open.value = true
}
defineExpose({ show })

/** A draft can already have new statuses from another day. */
function reference() {
  let n = 1
  while (props.statuses.some(s => s.id === 'new-' + n)) n++
  return 'new-' + n
}
function apply() {
  const existing = available.value.find(s => s.id === selected.value)
  const value = original.value && name.value.trim() === before.value ? original.value.name : name.value.trim()
  const duplicate = [...props.choices, ...props.statuses].some(s => s.id !== original.value?.id && s.name.toLowerCase() === value.toLowerCase())
  if (!existing && (!value || [...value].length > 60 || /^\p{Nd}+$/u.test(value) || duplicate)) {
    error.value = t('workflow.invalidStatus')
    return focusError('dialog[open]')
  }
  emit('apply', existing ? { ...existing } : {
    ...original.value, id: original.value?.id ?? reference(), name: value, statusCategory: category.value,
  })
  open.value = false
}
</script>

<template>
  <AppDialog v-model:open="open" :dirty="dirty" :title="t(original ? 'workflow.editStatus' : 'workflow.addStatus')">
    <FormField v-if="!original && available.length" :label="t('issue.status')"><SelectInput v-model="selected" dir="auto" :options="options" /></FormField>
    <template v-if="!selected">
      <p v-if="original && !isNew(original.id)" class="mb-3">{{ t('workflow.shared') }}</p>
      <FormField :label="t('workflow.statusName')" :error="error"><TextInput v-model="name" dir="auto" /></FormField>
      <FormField :label="t('workflow.category')"><SelectInput :model-value="category" @update:model-value="category = $event as Status['statusCategory']" :options="categories" /></FormField>
    </template>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="primary" @click="apply">{{ t('workflow.apply') }}</AppButton>
    </template>
  </AppDialog>
</template>
