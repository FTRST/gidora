<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FormField from '../ui/FormField.vue'
import TextInput from '../ui/TextInput.vue'
import { invalidEstimate, seconds, type Estimates } from './duration'

const model = defineModel<Estimates>({ required: true })
defineProps<{ error?: string }>()
const { t } = useI18n()
const keys = ['originalEstimate', 'remainingEstimate'] as const
</script>

<template>
  <FormField v-for="key in keys" :key="key" :label="t(key === 'originalEstimate' ? 'work.originalEstimate' : 'work.remainingEstimate')" :hint="t('work.hint')"
    :error="error && (invalidEstimate(model) ? model[key] && seconds(model[key]) == null : key === 'originalEstimate') ? error : undefined">
    <TextInput :model-value="model[key]" dir="ltr" @update:model-value="model = { ...model, [key]: $event }" />
  </FormField>
</template>
