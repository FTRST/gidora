<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import { isolate } from './schemes'

type Named = { id?: string; name?: string }
const props = defineProps<{ removed: Named[]; choices: Named[]; submitted: boolean }>()
const mapping = defineModel<Record<string, string>>({ required: true })
const { t } = useI18n()
const options = computed(() => [
  { value: '', label: t('security.choose') },
  ...props.choices.filter(l => l.id).map(l => ({ value: l.id!, label: l.name ?? '' })),
  { value: 'none', label: t('security.open') },
])
</script>

<template>
  <template v-if="removed.length">
    <p class="mb-3">{{ t('security.remap') }}</p>
    <FormField v-for="level in removed" :key="level.id" :label="t('security.replace', { name: isolate(level.name) })"
      :error="submitted && !mapping[level.id!] ? t('security.choose') : ''">
      <SelectInput v-model="mapping[level.id!]" :options="options" />
    </FormField>
  </template>
</template>
