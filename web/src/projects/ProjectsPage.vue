<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { showMore } from '../app/focus'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'
import { usePermissions } from './permissions'
import ProjectDialog from './ProjectDialog.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const { can, failed: permissionsFailed, loadPermissions } = usePermissions('permissions', () => 'CREATE_PROJECT')
const canCreate = computed(() => can('CREATE_PROJECT'))
const creating = ref(false)

// The text to look for is in the address, so a link shows the same list.
const query = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const archived = computed(() => route.query.archived === '1')
const typed = ref(query.value)
let timer: ReturnType<typeof setTimeout> | undefined
watch(typed, (text) => {
  clearTimeout(timer)
  if (text.trim() !== query.value) timer = setTimeout(() => show(text), 250)
})
function show(text: string, away = archived.value) {
  void router.replace({ query: { ...(text.trim() && { q: text.trim() }), ...(away && { archived: '1' }) } })
}
onBeforeUnmount(() => clearTimeout(timer))

const found = ref<Schemas['Project'][]>()
const total = ref(0)
const list = useTemplateRef<HTMLElement>('list')
const failed = ref(false)
let latest = 0

async function load(more = false) {
  const mine = ++latest
  failed.value = false
  if (!more) found.value = undefined
  let page
  try {
    page = (await api.GET('/rest/api/3/project/search', { params: { query: { query: query.value, status: [archived.value ? 'archived' : 'live'], orderBy: 'name', startAt: found.value?.length ?? 0, maxResults: 50 } } })).data
  } catch {
    // Handled below, like an answer without data.
  }
  if (mine !== latest) return
  failed.value = !page?.values
  if (!page?.values) return
  found.value = [...(found.value ?? []), ...page.values]
  total.value = page.total ?? 0
}
watch([query, archived], ([text]) => {
  if (text !== typed.value.trim()) typed.value = text // Back and Forward
  void load()
}, { immediate: true })
</script>

<template>
  <PageHeader :title="t('nav.projects')">
    <RouterLink v-if="session.administrator" to="/deleted-projects" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('trash.title') }}</RouterLink>
    <RouterLink v-if="session.administrator" to="/file-limits" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('files.title') }}</RouterLink>
    <AppButton v-if="canCreate" @click="creating = true">{{ t('project.create') }}</AppButton>
  </PageHeader>
  <div class="max-w-3xl">
    <EmptyState v-if="permissionsFailed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="loadPermissions">{{ t('error.retry') }}</AppButton></EmptyState>
    <FormField :label="t('project.find')"><TextInput v-model="typed" type="search" dir="auto" autocomplete="off" /></FormField>
    <CheckBox class="mb-2" :label="t('archive.onlyProjects')" :model-value="archived" @update:model-value="show(typed, $event)" />
    <ul v-if="found?.length" ref="list" class="border-t border-hair">
      <li v-for="project in found" :key="project.id" class="border-b border-hair">
        <RouterLink :to="`/projects/${project.key}`" class="group flex min-h-16 items-center gap-4 py-2 wrap-anywhere">
          <span class="min-w-0 grow">
            <bdi class="font-bold group-hover:underline">{{ project.name }}</bdi>
            <span class="block text-sm text-muted">{{ t('project.ledBy', { name: project.lead?.displayName ?? '' }) }}</span>
          </span>
          <bdi class="shrink-0 rounded bg-tag px-2 font-bold">{{ project.key }}</bdi>
        </RouterLink>
      </li>
    </ul>
    <EmptyState v-if="failed" class="mt-4" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load(!!found)">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!found" />
    <EmptyState v-else-if="found.length === 0 && query" :title="t('project.noMatch')" />
    <EmptyState v-else-if="found.length === 0 && archived" :title="t('archive.noProjects')" />
    <EmptyState v-else-if="found.length === 0" :title="t('project.none')" :text="canCreate ? t('project.noneAdmin') : t('project.noneMember')">
      <AppButton v-if="canCreate" variant="primary" @click="creating = true">{{ t('project.create') }}</AppButton>
    </EmptyState>
    <AppButton v-else-if="found.length < total" class="mt-4" @click="showMore(() => list, () => load(true))">{{ t('project.more') }}</AppButton>
  </div>
  <ProjectDialog v-model:open="creating" />
</template>
