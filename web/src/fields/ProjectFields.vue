<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { useChoices, type Option } from '../issues/choices'
import NotFoundPage from '../pages/NotFoundPage.vue'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import { all, fields } from './fields'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { option } = useChoices()
const projects = ref<Option[]>([])
const types = ref<Option[]>([])
const project = computed(() => String(route.query.project ?? projects.value[0]?.value ?? ''))
const type = computed(() => String(route.query.type ?? types.value[0]?.value ?? ''))
const rows = ref<Schemas['ProjectFieldBean'][]>([])
const custom = ref<Record<string, string>>({})
const screens = ref<Schemas['ScreenCatalogue']>()
const loading = ref(true)
const failed = ref(false)
const missing = ref(false)
const labels: Record<string, string> = {
  issuetype: 'issue.type', parent: 'parent.title', duedate: 'issue.dueDate', resolution: 'results.resolution',
  attachment: 'attachment.title', issuelinks: 'links.title', subtasks: 'parent.subtasks', watches: 'results.watchers',
  timeoriginalestimate: 'work.originalEstimate', timeestimate: 'work.remainingEstimate', timespent: 'work.timeSpent',
  sprint: 'sprint.title', closedSprints: 'sprint.closedTitle', votes: 'results.votes',
}

function required(f: Schemas['ProjectFieldBean']) {
  const reasons = []
  if (f.isRequired) reasons.push(t(f.fieldId!.startsWith('customfield_') ? 'fields.bySettings' : 'fields.builtIn'))
  const data = screens.value!
  const choices = data.assignments.filter(a => a.projectId === project.value)
  const choice = choices.find(a => a.issueTypeId === type.value) ?? choices.find(a => !a.issueTypeId)
  for (const mode of ['create', 'edit'] as const) {
    const screen = data.screens.find(s => s.id === (choice?.[mode] ?? choice?.id ?? '1'))
    if (screen?.fields.some(row => row.key === f.fieldId && row[mode] && row.required)) {
      reasons.push(t(mode === 'create' ? 'screens.onCreate' : 'screens.onEdit') + ' · ' + isolate(screen.name))
    }
  }
  return reasons.join(' · ')
}

let latest = 0
async function load() {
  const mine = ++latest
  failed.value = missing.value = false
  loading.value = true
  try {
    if (!screens.value) {
      const [list, active, catalogue] = await Promise.all([
        all<Schemas['Project']>(startAt => api.GET('/rest/api/3/project/search', { params: { query: { startAt, maxResults: 100, orderBy: 'name', status: ['live', 'archived'] } } })),
        fields(false), api.GET('/rest/gidora/1/screens'),
      ])
      if (mine !== latest) return
      if (!catalogue.data) throw catalogue.response
      screens.value = catalogue.data
      projects.value = list.map(p => ({ value: p.id!, label: isolate(p.name) + ' (' + isolate(p.key) + ')' }))
      custom.value = Object.fromEntries(active.map(f => [f.id, f.name]))
    }
    if (!project.value) return
    if (!projects.value.some(p => p.value === project.value)) {
      missing.value = true
      return
    }
    const id = Number(project.value)
    const result = await api.GET('/rest/api/3/issuetype/project', { params: { query: { projectId: id } } })
    if (mine !== latest) return
    if (!result.data) throw result.response
    types.value = result.data.map(v => option('type', v))
    if (!type.value) return
    if (!types.value.some(v => v.value === type.value)) {
      missing.value = true
      return
    }
    const query = { projectId: [id], workTypeId: [Number(type.value)], maxResults: 100 }
    const found = await all<Schemas['ProjectFieldBean']>(startAt =>
      api.GET('/rest/api/3/projects/fields', { params: { query: { ...query, startAt } } }))
    if (mine === latest) rows.value = found
  } catch (e) {
    if (mine !== latest) return
    if (e instanceof Response && e.status === 404) missing.value = true
    else failed.value = true
  } finally {
    if (mine === latest) loading.value = false
  }
}
watch(() => route.query, load, { immediate: true })
</script>

<template>
  <NotFoundPage v-if="missing" />
  <template v-else>
    <PageHeader :title="t('fields.byProject')">
      <RouterLink to="/fields" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('fields.title') }}</RouterLink>
      <RouterLink to="/screens" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('screens.title') }}</RouterLink>
    </PageHeader>
    <div class="max-w-3xl wrap-anywhere">
      <FormRow v-if="projects.length">
        <FormField :label="t('issue.project')">
          <SearchInput :model-value="project" :options="projects" @update:model-value="router.replace({ query: { project: $event } })" />
        </FormField>
        <FormField v-if="types.length" :label="t('issue.type')">
          <SelectInput :model-value="type" :options="types" @update:model-value="router.replace({ query: { project, type: $event } })" />
        </FormField>
      </FormRow>
      <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
      <LoadingSpinner v-else-if="loading" />
      <EmptyState v-else-if="!projects.length || !types.length || !rows.length" :title="t(projects.length ? 'fields.empty' : 'fields.noProjects')" />
      <template v-else>
        <p class="mb-3">{{ t('fields.requiredHint') }}</p>
        <ul>
          <li v-for="f in rows" :key="f.fieldId" class="border-t border-hair py-3">
            <RouterLink v-if="f.fieldId!.startsWith('customfield_')" :to="'/fields/' + f.fieldId + '/settings'" class="inline-flex min-h-11 max-w-full items-center font-bold text-accent underline">
              <bdi>{{ custom[f.fieldId!] ?? f.fieldId }}</bdi>
            </RouterLink>
            <strong v-else>{{ t(labels[f.fieldId!] ?? 'issue.' + f.fieldId) }}</strong>
            <p v-if="required(f)" class="font-bold">{{ t('screens.required') }} · {{ required(f) }}</p>
            <p v-if="f.description" dir="auto">{{ f.description }}</p>
          </li>
        </ul>
      </template>
    </div>
  </template>
</template>
