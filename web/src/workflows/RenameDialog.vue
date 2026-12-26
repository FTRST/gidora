<script setup lang="ts">
import { ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import TextInput from '../ui/TextInput.vue'
import type { Flow } from './graph'

/** `conflict` is the message about a change by someone else. Only reloading helps then. */
const props = defineProps<{ flow: Flow; conflict: string }>()
const emit = defineEmits<{ renamed: [name: string, version: number]; conflict: []; reload: [] }>()
/** Shared with the editor, because both raise the version. */
const busy = defineModel<boolean>('busy', { required: true })
const { t } = useI18n()
const open = ref(false)
const name = ref('')
const nameError = ref('')
const error = ref('')
const reloadButton = useTemplateRef('reloadButton')

function show() {
  if (busy.value) return
  name.value = props.flow.name
  nameError.value = error.value = ''
  open.value = true
}
defineExpose({ show })

async function save() {
  if (busy.value) return
  const value = name.value.trim()
  nameError.value = error.value = ''
  if (value === props.flow.name) {
    open.value = false
    return
  }
  if (!value || [...value].length > 255) {
    nameError.value = t('workflow.invalidName')
    return focusError('dialog[open]')
  }
  busy.value = true
  try {
    const { data, response, error: reason } = await api.PUT('/rest/gidora/1/workflow/{id}/name', {
      params: { path: { id: props.flow.id } }, body: { name: value, version: props.flow.version.versionNumber! },
    })
    if (data) {
      emit('renamed', data.name, data.version)
      open.value = false
    } else if (response.status === 409) {
      emit('conflict')
      void catchFocus(() => reloadButton.value?.$el)
    } else if ((reason as { errors?: Record<string, string> } | undefined)?.errors?.name) {
      nameError.value = t('workflow.invalidName')
      void focusError('dialog[open]')
    } else error.value = t('issue.saveFailed')
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}

function reload() {
  open.value = false
  emit('reload')
}
</script>

<template>
  <AppDialog v-model:open="open" :dirty="name !== flow.name" :title="t('workflow.rename')">
    <FormField :label="t('workflow.name')" :error="nameError"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
    <p role="alert" class="font-bold text-accent">{{ open ? (conflict ? t(conflict) : error) : '' }}</p>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="conflict" ref="reloadButton" @click="reload">{{ t('workflow.reload') }}</AppButton>
      <AppButton v-else variant="primary" @click="save">{{ t('action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
