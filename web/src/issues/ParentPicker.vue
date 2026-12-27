<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import type { Option } from './choices'
import { findParents, levels, typesByLevel, type TypeAt } from './levels'

// Finds a parent for an issue of a type: an issue for a sub-task, an epic for other
// issues. It shows nothing while the project has no epics to choose from.
const props = defineProps<{
  /** The ID of the project. */
  project: string
  /** The ID of the issue's type. */
  type: string
  /** The parent it has now. */
  current?: Option
  error?: string
  /** Says that there are no epics, instead of nothing. */
  explain?: boolean
}>()
const parent = defineModel<string>({ required: true })
const query = defineModel<string>('query', { default: '' })
const { t } = useI18n()
const types = ref<TypeAt[]>()
const found = ref<Option[]>([])
/** What was chosen stays in the list, so that a search can't change it unseen. */
const chosen = ref<Option>()
const typesFailed = ref(false)
const searchFailed = ref(false)
/** There was something to choose before any search. */
const some = ref<boolean>()
const attempt = ref(0)
const level = computed(() => types.value?.find((x) => x.id === props.type)?.level)
const above = computed(() => types.value?.filter((x) => level.value !== undefined && x.level === level.value + 1).map((x) => x.id) ?? [])
const required = computed(() => level.value === levels.subtask)
const options = computed(() => [
  { value: '', label: t(required.value ? 'links.choose' : 'issue.none') },
  ...(chosen.value && !found.value.some((o) => o.value === chosen.value!.value) ? [chosen.value] : []), ...found.value,
])

watch(parent, (key) => {
  chosen.value = [...options.value, ...(props.current ? [props.current] : [])].find((o) => o.value && o.value === key)
}, { immediate: true })
async function load() {
  const project = props.project
  typesFailed.value = false
  const all = project ? await typesByLevel(project) : []
  if (project !== props.project) return
  types.value = all
  typesFailed.value = !all
}
watch(() => props.project, (_, before) => {
  if (before) parent.value = query.value = ''
  types.value = undefined
  void load()
}, { immediate: true })
// A parent of one level can't be that of another.
watch(level, (now, before) => {
  if (now !== undefined && before !== undefined && now !== before) parent.value = query.value = ''
})

let latest = 0
watch([above, query, attempt], async ([ids, text]) => {
  const mine = ++latest
  if (!ids.length) {
    found.value = []
    searchFailed.value = false
    if (types.value) some.value = false
    return
  }
  let all: Option[] | undefined
  try {
    all = await findParents(props.project, ids, text)
  } catch {
    // Said below.
  }
  if (mine !== latest) return
  searchFailed.value = !all
  found.value = all ?? []
  if (!text) some.value = found.value.length > 0
  const exact = text && found.value.find((o) => o.value === text.trim().toUpperCase())
  if (exact) parent.value = exact.value
}, { immediate: true })
</script>

<template>
  <template v-if="above.length && (required || some || chosen)">
    <FormField :label="t('parent.find')"><TextInput v-model="query" type="search" dir="auto" autocomplete="off" /></FormField>
    <FormField :label="t('parent.title') + (required ? ' *' : '')" :error="error"><SelectInput v-model="parent" dir="auto" :options="options" /></FormField>
  </template>
  <p v-else-if="explain && some === false">{{ t('parent.noEpics') }}</p>
  <div role="alert">
    <div v-if="typesFailed || searchFailed" class="mb-4 flex flex-wrap items-center gap-4">
      <p class="min-w-0 grow">{{ t('issue.choicesFailed') }}</p>
      <AppButton @click="typesFailed ? load() : attempt++">{{ t('error.retry') }}</AppButton>
    </div>
  </div>
</template>
