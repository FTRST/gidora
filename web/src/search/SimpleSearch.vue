<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { catchFocus } from '../app/focus'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import { fields, type Controls } from './query'

const props = defineProps<{ values: Controls }>()
const emit = defineEmits<{ change: [values: Controls] }>()
const { t } = useI18n()
const name = useNames()
const expanded = ref(false)
// Searches when someone is done typing, not at every letter.
const words = ref(props.values.text)
watch(() => props.values.text, (text) => { words.value = text })
const count = computed(() => Object.values(props.values).filter(Boolean).length)
type Option = { value: string; label: string }
const projects = shallowRef<Option[]>([])
const people = shallowRef<Option[]>([])
const types = shallowRef<Option[]>([])
const statuses = shallowRef<Option[]>([])
const failed = ref(false)

const controller = new AbortController()
const { signal } = controller
onBeforeUnmount(() => controller.abort())
async function load() {
  failed.value = false
  try {
    const [type, status] = await Promise.all([api.GET('/rest/api/3/issuetype', { signal }), api.GET('/rest/api/3/status', { signal })])
    if (!type.data || !status.data) throw new Error()
    const choice = (x: { name?: string }) => ({ value: x.name!, label: x.name! })
    types.value = type.data.map(choice)
    statuses.value = status.data.map(choice)
    const all: Option[] = []
    for (;;) {
      const { data } = await api.GET('/rest/api/3/project/search', { signal, params: { query: { startAt: all.length, maxResults: 100 } } })
      if (!data?.values) throw new Error()
      for (const p of data.values) all.push({ value: p.key!, label: `${p.name} (${p.key})` })
      if (!data.values.length || data.isLast) break
    }
    projects.value = all
    const users: Option[] = []
    for (;;) {
      const { data } = await api.GET('/rest/api/3/users/search', { signal, params: { query: { startAt: users.length, maxResults: 100 } } })
      if (!data) throw new Error()
      for (const u of data) users.push({ value: '=' + u.accountId, label: u.displayName! })
      if (data.length < 100) break
    }
    people.value = users
  } catch {
    failed.value = true
  }
}
onMounted(load)
const root = useTemplateRef<HTMLElement>('root')
async function retry() {
  await load()
  void catchFocus(() => root.value?.querySelector<HTMLElement>('[role=combobox]'))
}

const labels = { project: 'issue.project', type: 'issue.type', status: 'issue.status', assignee: 'issue.assignee', attachments: 'attachment.title' }

function options(key: (typeof fields)[number]) {
  const choices = [{ value: '', label: t('search.any') }]
  if (key === 'project') choices.push(...projects.value)
  else if (key === 'attachments') choices.push({ value: 'present', label: t('search.withFiles') }, { value: 'empty', label: t('search.withoutFiles') })
  else if (key === 'assignee') choices.push({ value: 'me', label: t('search.me') }, { value: 'empty', label: t('issue.nobody') }, ...people.value)
  else for (const o of key === 'type' ? types.value : statuses.value) choices.push({ value: o.value, label: name(key, o.label) })
  const value = props.values[key]
  if (!choices.some((o) => o.value === value)) choices.push({ value, label: key === 'assignee' ? value.slice(1) : value })
  return choices
}
</script>

<template>
  <AppButton class="mb-3 md:hidden" :aria-expanded="expanded" @click="expanded = !expanded">{{ t('search.controls', { count }) }}</AppButton>
  <div ref="root" :class="{ 'max-md:hidden': !expanded }">
    <FormRow>
      <FormField v-for="key in fields" class="grid-cols-1" :key="key" :label="t(labels[key])">
        <SearchInput v-if="key === 'project' || key === 'assignee'" :people="key === 'assignee'" :options="options(key)" :model-value="values[key]" @update:model-value="emit('change', { ...values, [key]: $event })" />
        <SelectInput v-else dir="auto" :options="options(key)" :model-value="values[key]" @update:model-value="emit('change', { ...values, [key]: $event })" />
      </FormField>
      <FormField :label="t('search.words')">
        <TextInput dir="auto" type="search" v-model="words" @change="emit('change', { ...values, text: words })" />
      </FormField>
    </FormRow>
    <p v-if="failed" role="alert">{{ t('issue.choicesFailed') }} <AppButton @click="retry">{{ t('error.retry') }}</AppButton></p>
  </div>
</template>
