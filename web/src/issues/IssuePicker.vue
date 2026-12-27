<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { quote } from '../search/query'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import { issues } from '../ui/sources'

const props = defineProps<{ error?: string; except?: string; project?: string }>()
const issue = defineModel<string>({ required: true })
const { t } = useI18n()
const search = computed(() => issues(props.project ? `project = ${quote(props.project)}` : undefined, props.except))
</script>

<template>
  <FormField :label="t('issue.title') + ' *'" :hint="t('links.find')" :error="error">
    <SearchInput v-model="issue" :search="search" />
  </FormField>
</template>
