<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'

// Asks for the name and description of a new dashboard, of a copy, or of one that is there.
const props = defineProps<{ mode: 'create' | 'copy' | 'edit'; dashboard?: Schemas['Dashboard'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [dashboard: Schemas['Dashboard']] }>()
const { t } = useI18n()
const name = ref('')
const description = ref('')
const nameError = ref('')
const descriptionError = ref('')
const error = ref('')
const before = computed(() => props.mode === 'create' ? undefined : props.dashboard)
const dirty = computed(() => name.value !== (props.mode === 'edit' ? before.value?.name : '') || description.value !== (before.value?.description ?? ''))
const texts = {
  create: ['dashboard.create', 'action.create'], copy: ['dashboard.copy', 'action.duplicate'], edit: ['dashboard.edit', 'action.save'],
} as const
watch(open, () => {
  name.value = props.mode === 'edit' ? before.value?.name ?? '' : ''
  description.value = before.value?.description ?? ''
  nameError.value = descriptionError.value = error.value = ''
})

async function send() {
  const body = { name: name.value.trim(), description: description.value, sharePermissions: [] as Schemas['SharePermission'][], editPermissions: [] }
  if (props.mode === 'create') return api.POST('/rest/api/3/dashboard', { body })
  const params = { path: { id: props.dashboard!.id! } }
  if (props.mode === 'copy') return api.POST('/rest/api/3/dashboard/{id}/copy', { params, body })
  // Saving replaces the shares, so send back what they are now.
  const now = await api.GET('/rest/api/3/dashboard/{id}', { params })
  if (!now.data) return now
  return api.PUT('/rest/api/3/dashboard/{id}', { params, body: { ...body, sharePermissions: now.data.sharePermissions ?? [] } })
}

let busy = false
async function save() {
  if (busy) return
  const length = [...name.value.trim()].length
  nameError.value = !length || length > 255 ? t('filter.invalid') : ''
  descriptionError.value = [...description.value].length > 10000 ? t('dashboard.descriptionTooLong') : ''
  error.value = ''
  if (nameError.value || descriptionError.value) return focusError('#dashboard-form')
  busy = true
  try {
    const { data, error: problem } = await send()
    if (data) {
      open.value = false
      return emit('saved', data)
    }
    const fields = (problem as Schemas['ErrorCollection'] | undefined)?.errors
    if (fields?.name) {
      nameError.value = t('dashboard.duplicate')
      void focusError('#dashboard-form')
    } else error.value = t(fields?.owner ? 'dashboard.limit' : 'issue.saveFailed')
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(texts[mode][0])" :dirty="dirty">
    <form id="dashboard-form" novalidate @submit.prevent="save">
      <p v-if="mode === 'copy'" class="mb-4">{{ t('dashboard.copyText') }}</p>
      <FormField :label="t('project.name')" :error="nameError"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
      <FormField :label="t('issue.description')" :error="descriptionError"><TextArea v-model="description" /></FormField>
      <p role="alert" class="font-bold text-accent">{{ error }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="dashboard-form" variant="primary">{{ t(texts[mode][1]) }}</AppButton>
    </template>
  </AppDialog>
</template>
