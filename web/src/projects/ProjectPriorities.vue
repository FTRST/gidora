<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { failure } from '../fields/fields'
import PriorityName from '../issues/PriorityName.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

// The priority scheme of a project, and the priorities it offers. Only server administrators read schemes.
const props = defineProps<{ project: string }>()
const { t } = useI18n()
const session = useSessionStore()
const data = ref<Schemas['PriorityCatalogue']>()
const error = ref('')
const current = computed(() => data.value?.schemes.find((s) => s.projects.some((p) => p.id === props.project)))
const offered = computed(() => current.value?.priorityIds.map((id) => data.value!.priorities.find((p) => p.id === id)!).filter(Boolean) ?? [])
const usual = computed(() => current.value?.defaultPriorityId ?? offered.value[0]?.id)
let latest = 0

async function load() {
  if (!session.administrator) return
  const mine = ++latest
  error.value = ''
  try {
    const { data: found, response } = await api.GET('/rest/gidora/1/priorities')
    if (mine !== latest) return
    if (found) data.value = found
    else error.value = failure(response.status)
  } catch {
    if (mine === latest) error.value = 'issue.saveFailed'
  }
}
void load()
</script>

<template>
  <section v-if="session.administrator" class="min-w-0 wrap-anywhere">
    <h2 class="text-lg">{{ t('priorities.scheme') }}</h2>
    <LoadingSpinner v-if="!data && !error" />
    <p v-else-if="error" role="alert" class="text-accent">{{ t(error) }} <AppButton @click="load">{{ t('error.retry') }}</AppButton></p>
    <template v-else-if="current">
      <p><bdi class="font-bold">{{ current.name }}</bdi></p>
      <p v-if="current.description" class="whitespace-pre-wrap"><bdi>{{ current.description }}</bdi></p>
      <ul class="mb-2 flex flex-wrap gap-x-4 gap-y-1">
        <li v-for="priority in offered" :key="priority.id" class="min-w-0">
          <PriorityName :priority="priority" />
          <span v-if="usual === priority.id"> · {{ t('priorities.defaultPriority') }}</span>
        </li>
      </ul>
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/priority-schemes">{{ t('priorities.choose') }}</RouterLink>
    </template>
    <p v-else>{{ t('issue.none') }}</p>
  </section>
</template>
