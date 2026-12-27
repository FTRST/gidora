<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import { issues } from '../ui/sources'
import type { Option } from './choices'
import { levels, typesByLevel, type TypeAt } from './levels'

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
const { t } = useI18n()
const types = ref<TypeAt[]>()
const typesFailed = ref(false)
const some = ref<boolean>()
const searchFailed = ref(false)
const attempt = ref(0)
const level = computed(() => types.value?.find((x) => x.id === props.type)?.level)
const above = computed(() => types.value?.filter((x) => level.value !== undefined && x.level === level.value + 1).map((x) => x.id) ?? [])
const required = computed(() => level.value === levels.subtask)
const search = computed(() => issues(`project = ${props.project} AND type in (${above.value.join(', ')})`))
const options = computed(() => [
  ...(required.value ? [] : [{ value: '', label: t('issue.none') }]),
  ...(props.current ? [props.current] : []),
])

async function load() {
  const project = props.project
  typesFailed.value = false
  const all = project ? await typesByLevel(project) : []
  if (project !== props.project) return
  types.value = all
  typesFailed.value = !all
}
watch(() => props.project, (_, before) => {
  if (before) parent.value = ''
  types.value = undefined
  void load()
}, { immediate: true })
// A parent of one level can't be that of another.
watch(level, (now, before) => {
  if (now !== undefined && before !== undefined && now !== before) parent.value = ''
})

watch([above, attempt], async ([ids], _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => controller.abort())
  some.value = false
  searchFailed.value = false
  if (!ids.length || required.value) return
  try {
    const result = await search.value('', controller.signal)
    if (!controller.signal.aborted) some.value = !!result.options.length
  } catch {
    if (!controller.signal.aborted) searchFailed.value = true
  }
}, { immediate: true })
</script>

<template>
  <FormField v-if="above.length && (required || some || parent)" :label="t('parent.title') + (required ? ' *' : '')" :hint="t('parent.find')" :error="error">
    <SearchInput v-model="parent" clearable :options="options" :search="search" />
  </FormField>
  <p v-else-if="explain && some === false">{{ t('parent.noEpics') }}</p>
  <div role="alert">
    <div v-if="typesFailed || searchFailed" class="mb-4 flex flex-wrap items-center gap-4">
      <p class="min-w-0 grow">{{ t('issue.choicesFailed') }}</p>
      <AppButton @click="typesFailed ? load() : attempt++">{{ t('error.retry') }}</AppButton>
    </div>
  </div>
</template>
