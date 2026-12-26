<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { focusError } from '../app/focus'
import { encode } from '../issues/customFields'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import TextInput from '../ui/TextInput.vue'
import type { EstimateField } from './estimates'

const props = defineProps<{ issue?: { id: string; key: string; value?: number | null }; field: EstimateField; boardId: number }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [issue: { id: string; key: string }, value: number | null] }>()
const { t, locale } = useI18n()
const initial = computed(() => String(props.issue?.value ?? ''))
const text = ref('')
const error = ref('')
const busy = ref(false)
watch(open, () => {
  text.value = initial.value
  error.value = ''
})

async function save() {
  if (busy.value) return
  const issue = props.issue!
  const { value = null, error: wrong } = encode({ key: props.field.id, name: '', kind: 'float', options: [] }, text.value.trim(), locale.value)
  error.value = wrong ? t(wrong) : ''
  if (!wrong) {
    busy.value = true
    let code = 0
    try {
      const { response } = await api.PUT('/rest/agile/1.0/issue/{issueIdOrKey}/estimation', {
        params: { path: { issueIdOrKey: issue.id }, query: { boardId: props.boardId } }, body: { value: value === null ? '' : JSON.stringify(value) },
      })
      code = response.status
    } catch {
      // Reported below.
    }
    busy.value = false
    if (code === 200) emit('saved', issue, value as number | null)
    // It may have been closed, and opened for another issue.
    if (!open.value || props.issue !== issue) return
    if (code === 200) {
      open.value = false
      return
    }
    error.value = t(code === 400 ? 'estimate.refused' : code === 403 ? 'estimate.notAllowed' : code === 404 ? 'issue.notFoundText' : 'issue.saveFailed')
  }
  void focusError('#estimate-form')
}
</script>

<template>
  <AppDialog v-model:open="open" :title="`${t('estimate.label')} · ${issue?.key}`" :dirty="text !== initial">
    <form id="estimate-form" novalidate @submit.prevent="save">
      <FormField :label="field.name" :hint="t('estimate.blank')" :error="error"><TextInput v-model="text" dir="auto" autocomplete="off" /></FormField>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="primary" @click="save">{{ t('action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
