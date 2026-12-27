<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { isFull, useLimits } from './files'

// What the files of a project use and may use, for the people who manage it.
// They only read it here: server administrators set the limit on their page.
const props = defineProps<{ project: string }>()
const { t } = useI18n()
const session = useSessionStore()
const { size, limitText } = useLimits()
const use = ref<Schemas['FileUse']>()
const loading = ref(true)
const hidden = ref(false)

async function load() {
  loading.value = true
  try {
    const { data, response } = await api.GET('/rest/gidora/1/project/{projectIdOrKey}/files', { params: { path: { projectIdOrKey: props.project } } })
    use.value = data
    // 403 and 404 mean that this person doesn't manage the project.
    hidden.value = response.status === 403 || response.status === 404
  } catch {
    // Said below, like an answer without data.
  }
  loading.value = false
}
onMounted(load)
</script>

<template>
  <section v-if="!hidden" class="min-w-0 wrap-anywhere">
    <h2 class="mb-2 text-lg">{{ t('attachment.title') }}</h2>
    <LoadingSpinner v-if="loading" />
    <EmptyState v-else-if="!use" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <template v-else>
      <p>{{ t('files.used', { size: size(use.used) }) }}</p>
      <p v-if="use.limit === null">{{ t('files.unlimited') }}</p>
      <p v-else>{{ t('files.limit', { limit: limitText(use.own ? use.limit : null, use.limit) }) }}</p>
      <template v-if="isFull(use.used, use.limit)">
        <!-- A thick rule and words, not a color. -->
        <p class="my-2 border-s-4 border-rule ps-3 font-bold">{{ t('files.full') }}</p>
        <p>{{ t('files.makeRoom') }}</p>
      </template>
      <RouterLink v-if="session.administrator" to="/file-limits" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('files.title') }}</RouterLink>
    </template>
  </section>
</template>
