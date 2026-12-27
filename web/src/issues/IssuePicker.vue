<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { plainText } from '../search/suggestions'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import { findInProject } from './levels'

// Finds one of the issues that the reader can see, by a part of its key or summary.
const props = defineProps<{
  error?: string
  /** The key of an issue that can't be chosen. */
  except?: string
  /** The key of a project, to find only its issues. */
  project?: string
}>()
const issue = defineModel<string>({ required: true })
const query = defineModel<string>('query', { required: true })
const { t } = useI18n()
const found = ref<{ value: string; label: string }[]>([])
const failed = ref(false)
const options = computed(() => [
  { value: '', label: t(failed.value ? 'issue.loadChoicesFailed' : found.value.length ? 'links.choose' : 'search.none') }, ...found.value,
])
let latest = 0
watch(query, async (text) => {
  const mine = ++latest
  const typed = text.trim()
  failed.value = false
  let issues: typeof found.value | undefined
  try {
    if (props.project) issues = await findInProject(props.project, typed)
    else {
      const { data } = await api.GET('/rest/api/3/jql/autocompletedata/suggestions', { params: { query: { fieldName: 'issue', fieldValue: typed } } })
      issues = data?.results?.map(({ value = '', displayName = '' }) => ({ value, label: plainText(displayName) })).filter((i) => i.value !== props.except)
    }
  } catch {
    // Said in the list, like any other failure.
  }
  if (mine !== latest) return
  failed.value = !issues
  found.value = issues ?? []
  const exact = found.value.find((i) => i.value === typed.toUpperCase())
  if (exact) issue.value = exact.value
  else if (!found.value.some((i) => i.value === issue.value)) issue.value = ''
}, { immediate: true })
</script>

<template>
  <FormField :label="t('links.find')"><TextInput v-model="query" type="search" dir="auto" autocomplete="off" /></FormField>
  <FormField :label="t('issue.title') + ' *'" :error="error"><SelectInput v-model="issue" dir="auto" :options="options" /></FormField>
</template>
