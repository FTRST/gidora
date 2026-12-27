<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'

// How to get a secret. `optional` also offers to go without.
export type SecretKind = 'random' | 'own' | 'none'
const props = defineProps<{ optional?: boolean; error?: string }>()
const kind = defineModel<SecretKind>('kind', { required: true })
const own = defineModel<string>('own', { required: true })
const { t } = useI18n()
const options = computed(() => [
  { value: 'random', label: t('webhook.secretRandom') },
  { value: 'own', label: t('webhook.secretOwn') },
  ...props.optional ? [{ value: 'none', label: t('webhook.secretNone') }] : [],
])
</script>

<template>
  <FormField :label="t('webhook.secret')" :hint="t('webhook.secretHint')">
    <SelectInput :model-value="kind" :options="options" @update:model-value="kind = $event as SecretKind" />
  </FormField>
  <FormField v-if="kind === 'own'" :label="t('webhook.ownSecret')" :hint="t('webhook.ownSecretHint')" :error="error">
    <TextInput v-model="own" dir="ltr" autocomplete="off" autocapitalize="off" spellcheck="false" />
  </FormField>
</template>
