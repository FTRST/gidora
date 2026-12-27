<script setup lang="ts">
import { onBeforeUnmount, ref, shallowReactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { attempt, myOpenIssues, readIssues, recentlyChanged, type Content, type Problem } from '../dashboards/content'
import DashboardView from '../dashboards/DashboardView.vue'
import GadgetView from '../dashboards/GadgetView.vue'
import { useSessionStore } from '../stores/session'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'

// Shows the dashboard that this person chose. Without one, it shows
// something useful without saving anything.
const { t } = useI18n()
const session = useSessionStore()
const status = ref<'loading' | 'chosen' | 'usual'>('loading')
const dashboard = ref<Schemas['Dashboard']>()
const projects = ref<Schemas['Project'][]>()
const total = ref<number>()
const controller = new AbortController()
const { signal } = controller
onBeforeUnmount(() => controller.abort())

const parts = [
  { name: 'dashboard.myIssues', jql: myOpenIssues, columns: ['status', 'priority'] },
  { name: 'home.recent', jql: recentlyChanged, columns: ['status', 'updated'] },
].map((part) => shallowReactive({ ...part, state: undefined as Content | Problem | undefined }))
async function load(part: (typeof parts)[number]) {
  part.state = undefined
  const state = await attempt(readIssues(part.jql, { columns: part.columns, rows: 10 }, signal))
  if (!signal.aborted) part.state = state
}

async function start() {
  try {
    const { data } = await api.GET('/rest/gidora/1/home', { signal })
    if (data?.dashboardId) dashboard.value = (await api.GET('/rest/api/3/dashboard/{id}', { signal, params: { path: { id: data.dashboardId } } })).data
  } catch {
    // The usual page helps more than an error.
  }
  if (signal.aborted) return
  status.value = dashboard.value ? 'chosen' : 'usual'
  if (dashboard.value) return
  for (const part of parts) void load(part)
  try {
    const { data } = await api.GET('/rest/api/3/project/search', { signal, params: { query: { orderBy: 'name', maxResults: 5 } } })
    projects.value = data?.values
    total.value = data?.total
  } catch {
    // The link to all projects is still there.
  }
}
void start()
const link = 'inline-flex min-h-11 items-center font-bold text-accent underline'
</script>

<template>
  <PageHeader :title="dashboard?.name ?? t('nav.home')" :plain="!!dashboard">
    <RouterLink v-if="dashboard" :to="`/dashboards/${dashboard.id}`" :class="link">{{ t('home.open') }}</RouterLink>
  </PageHeader>
  <LoadingSpinner v-if="status === 'loading'" />
  <DashboardView v-else-if="dashboard" :id="Number(dashboard.id)" :owner-at-home="dashboard.isWritable" />
  <template v-else>
    <p v-if="total === 0" class="mb-4 text-lg">{{ t('home.summary') }}</p>
    <EmptyState v-if="total === 0" :title="t('home.welcome')" :text="t(session.administrator ? 'home.startAdmin' : 'project.noneMember')">
      <RouterLink v-if="session.administrator" to="/projects" :class="link">{{ t('nav.projects') }}</RouterLink>
    </EmptyState>
    <div v-else class="grid grid-cols-1 gap-4 lg:grid-cols-2 lg:grid-rows-[auto_auto_1fr]">
      <GadgetView v-for="part in parts" :key="part.name" class="self-start lg:last-of-type:row-span-3" :title="t(part.name)" :state="part.state" :busy="!part.state" @retry="load(part)" />
      <section aria-labelledby="home-projects" class="lg:col-start-1 min-w-0 wrap-anywhere">
        <h2 id="home-projects" class="text-lg">{{ t('nav.projects') }}</h2>
        <ul>
          <li v-for="p in projects" :key="p.id"><RouterLink :to="`/projects/${p.key}`" :class="link"><span class="min-w-0"><bdi>{{ p.name }}</bdi> (<bdi>{{ p.key }}</bdi>)</span></RouterLink></li>
        </ul>
        <RouterLink to="/projects" :class="link">{{ t('home.allProjects') }}</RouterLink>
      </section>
      <section aria-labelledby="home-dashboards" class="lg:col-start-1 min-w-0">
        <h2 id="home-dashboards" class="text-lg">{{ t('nav.dashboards') }}</h2>
        <p class="max-w-prose">{{ t('home.dashboards') }}</p>
        <RouterLink to="/dashboards" :class="link">{{ t('home.allDashboards') }}</RouterLink>
      </section>
    </div>
    <p class="mt-8 max-w-prose text-sm text-muted">
      {{ t('home.status') }}
      <a class="text-accent underline hover:text-accent-hover" href="https://github.com/occupysaas/gidora/issues/new?template=interface-feedback.yml">{{ t('home.feedback') }}</a>
    </p>
  </template>
</template>
