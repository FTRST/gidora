<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useNames } from '../issues/names'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import type { Status } from './graph'

const props = defineProps<{ removed: Status[]; choices: Status[]; attempted: boolean }>()
const targets = defineModel<Record<string, string>>({ required: true })
const { t } = useI18n()
const display = useNames()
const options = computed(() => [{ value: '', label: t('workflow.choose') }, ...props.choices.map(s => ({ value: s.id, label: display('status', s.name) }))])
</script>

<template>
  <div v-if="removed.length" class="wrap-anywhere">
    <p class="mb-3">{{ t('workflow.replace') }}</p>
    <FormField v-for="s in removed" :key="s.id" dir="auto" :label="t('workflow.replacement', { name: '\u2068' + display('status', s.name) + '\u2069' })" :error="attempted && !targets[s.id] ? t('workflow.choose') : ''">
      <SelectInput v-model="targets[s.id]" dir="auto" :options="options" />
    </FormField>
  </div>
</template>
