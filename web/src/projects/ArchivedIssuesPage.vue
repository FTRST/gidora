<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import ArchiveDialog from '../archive/ArchiveDialog.vue'
import { archiveIssue } from '../archive/archive'
import { useDates } from '../app/dates'
import { catchFocus, showMore } from '../app/focus'
import TypeName from '../issues/TypeName.vue'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'

type Issue = Schemas['ArchivedIssue']
const { t } = useI18n()
const { formatTime } = useDates()
const route = useRoute()
const router = useRouter()
const project = computed(() => String(route.params.key))

// The text to look for is in the address, so a link shows the same list.
const query = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const typed = ref(query.value)
let timer: ReturnType<typeof setTimeout> | undefined
watch(typed, (text) => {
  clearTimeout(timer)
  if (text.trim() !== query.value) timer = setTimeout(() => router.replace({ query: text.trim() ? { q: text.trim() } : {} }), 250)
})
onBeforeUnmount(() => { clearTimeout(timer); latest++ })

const found = ref<Issue[]>()
const total = ref(0)
const canRestore = ref(false)
const status = ref<'ready' | 'failed' | 'missing'>('ready')
const list = useTemplateRef<HTMLElement>('list')
let latest = 0
async function load(more = false) {
  const mine = ++latest
  status.value = 'ready'
  if (!more) found.value = undefined
  try {
    const { data, response } = await api.GET('/rest/gidora/1/project/{projectIdOrKey}/archived-issues', {
      params: { path: { projectIdOrKey: project.value }, query: { query: query.value, startAt: found.value?.length ?? 0, maxResults: 50 } },
    })
    if (mine !== latest) return
    if (data) {
      found.value = [...(found.value ?? []), ...data.values]
      total.value = data.total
      canRestore.value = data.canRestore
    } else status.value = response.status === 404 ? 'missing' : 'failed'
  } catch {
    if (mine === latest) status.value = 'failed'
  }
}
watch([project, query], ([, text]) => {
  if (text !== typed.value.trim()) typed.value = text // Back and Forward
  void load()
}, { immediate: true })

const archived = ({ at, by }: Issue) => by?.displayName
  ? t('archive.by', { date: formatTime(at), name: isolate(by.displayName) }) : t('archive.at', { date: formatTime(at) })

const open = ref(false)
const chosen = ref<Issue>()
const done = ref('')
function start(issue: Issue) {
  chosen.value = issue
  open.value = true
}
async function restored() {
  done.value = chosen.value!.key
  await load()
  void catchFocus(() => document.querySelector<HTMLElement>('#restored a') ?? document.querySelector<HTMLElement>('main h1'))
}
</script>

<template>
  <PageHeader :title="t('archive.issues')">
    <RouterLink :to="`/projects/${project}`" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('issue.project') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="status === 'missing'" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <div v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('archive.about') }}</p>
    <div id="restored" role="status">
      <p v-if="done" class="mb-4 rounded border border-rule px-4 py-2">
        {{ t('archive.restored') }}
        <RouterLink :to="`/browse/${done}`" class="inline-flex min-h-11 items-center font-bold text-accent underline"><bdi>{{ done }}</bdi></RouterLink>
      </p>
    </div>
    <FormField :label="t('links.find')"><TextInput v-model="typed" type="search" dir="auto" autocomplete="off" /></FormField>
    <ul v-if="found?.length" ref="list">
      <li v-for="issue in found" :key="issue.id" class="border-t border-hair py-3">
        <RouterLink :id="`archived-${issue.id}`" :to="`/browse/${issue.key}`" class="flex min-h-11 flex-wrap items-center gap-x-2 hover:underline">
          <bdi class="font-bold">{{ issue.key }}</bdi> <bdi class="min-w-0">{{ issue.summary }}</bdi>
        </RouterLink>
        <p class="flex flex-wrap gap-x-3 text-sm text-muted"><TypeName :type="issue.issueType" /> <span>{{ archived(issue) }}</span></p>
        <p v-if="issue.withParent" class="text-sm text-muted">{{ t('archive.withParent') }}</p>
        <AppButton v-else-if="canRestore" class="mt-2" :aria-describedby="`archived-${issue.id}`" @click="start(issue)">{{ t('archive.restore') }}</AppButton>
      </li>
    </ul>
    <EmptyState v-if="status === 'failed'" class="mt-4" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load(!!found)">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!found" />
    <EmptyState v-else-if="!found.length" :title="t(query ? 'archive.noMatch' : 'archive.none')" />
    <AppButton v-else-if="found.length < total" class="mt-4" @click="showMore(() => list, () => load(true))">{{ t('project.more') }}</AppButton>
  </div>
  <ArchiveDialog v-model:open="open" :title="t('archive.restoreIssue')" :away="false" :run="() => archiveIssue(chosen!.key, false)" @done="restored">
    <p v-if="chosen"><bdi class="font-bold">{{ chosen.key }}</bdi> <bdi>{{ chosen.summary }}</bdi></p>
    <p>{{ t('archive.restoreIssueText') }}</p>
  </ArchiveDialog>
</template>
