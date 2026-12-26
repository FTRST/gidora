<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'

// Finds one of the people that the reader can see.
defineProps<{ error?: string }>()
const person = defineModel<string>({ required: true })
/** The name of the person, for a page that shows them before saving. */
const name = defineModel<string>('name')
const { t } = useI18n()
const query = ref('')
const found = ref<Schemas['User'][]>([])
const failed = ref(false)
const options = computed(() => [
  { value: '', label: t(failed.value ? 'issue.loadChoicesFailed' : found.value.length ? 'groups.choose' : 'people.empty') },
  ...found.value.map((u) => ({ value: u.accountId ?? '', label: u.emailAddress ? `${u.displayName} (${u.emailAddress})` : u.displayName ?? '' })),
])
watch(person, (id) => { name.value = found.value.find((u) => u.accountId === id)?.displayName ?? '' })
let latest = 0
watch(query, async (text) => {
  const mine = ++latest
  failed.value = false
  let users: Schemas['User'][] | undefined
  try {
    users = (await api.GET('/rest/api/3/user/search', { params: { query: { query: text, maxResults: 20 } } })).data
  } catch {
    // Said in the list, like any other failure.
  }
  if (mine !== latest) return
  failed.value = !users
  found.value = users ?? []
  if (!found.value.some((u) => u.accountId === person.value)) person.value = ''
}, { immediate: true })
</script>

<template>
  <FormField :label="t('people.find')"><TextInput v-model="query" type="search" dir="auto" autocomplete="off" /></FormField>
  <FormField :label="t('members.person')" :error="error"><SelectInput v-model="person" dir="auto" :options="options" /></FormField>
</template>
