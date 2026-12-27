<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, showMore } from '../app/focus'
import { usePermissions } from '../projects/permissions'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import ClosedSprintIssues from './ClosedSprintIssues.vue'
import SprintDialog from './SprintDialog.vue'
import SprintHeader from './SprintHeader.vue'
import { sprintActions, type Sprint, type SprintAction } from './sprints'

const { t } = useI18n()
const route = useRoute()
const project = computed(() => String(route.params.key))
const { can, failed: permissionsFailed, missing, loadPermissions } = usePermissions('projectKey', () => project.value)
const sprints = shallowRef<Schemas['ClosedSprint'][]>([])
const isLast = ref(false)
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const list = useTemplateRef<HTMLElement>('list')
let latest = 0

/** Reads the next sprints, after those that are here already. */
async function load() {
  const mine = ++latest
  status.value = 'loading'
  try {
    const { data, response } = await api.GET('/rest/gidora/1/project/{projectIdOrKey}/closed-sprints', {
      params: { path: { projectIdOrKey: project.value }, query: { startAt: sprints.value.length } },
    })
    if (mine !== latest) return
    if (response.status === 404) {
      status.value = 'missing'
      return
    }
    if (!data) throw new Error()
    // One that closed just now pushes the others down.
    const known = new Set(sprints.value.map((s) => s.sprint.id))
    sprints.value = sprints.value.concat(data.values.filter((s) => !known.has(s.sprint.id)))
    isLast.value = data.isLast
    status.value = 'ready'
  } catch {
    if (mine === latest) status.value = 'failed'
  }
}
watch(project, () => {
  sprints.value = []
  notice.value = ''
  void load()
})

const notice = ref('')
const acting = ref(false)
const action = ref<SprintAction>('edit')
const chosen = shallowRef<Sprint>()
// Deleting one changes what the team has on record.
const actions = computed<SprintAction[]>(() => !can('MANAGE_SPRINTS_PERMISSION') ? [] : can('ADMINISTER_PROJECTS') ? ['edit', 'delete'] : ['edit'])
function act(what: SprintAction, sprint: Sprint) {
  notice.value = ''
  action.value = what
  chosen.value = sprint
  acting.value = true
}
function acted(what: SprintAction, { id, name, goal }: { id: number; name: string; goal: string }) {
  notice.value = t(sprintActions[what].done, { name })
  if (what === 'edit') {
    sprints.value = sprints.value.map((s) => s.sprint.id === id ? { ...s, sprint: { ...s.sprint, name, goal } } : s)
    return
  }
  sprints.value = sprints.value.filter((s) => s.sprint.id !== id)
  if (!sprints.value.length && !isLast.value) void load()
  void catchFocus(() => document.querySelector<HTMLElement>('main h1'))
}
void load()
</script>

<template>
  <PageHeader :title="t('sprint.closedTitle')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/backlog', query: { project } }">{{ t('nav.backlog') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project}/reports`">{{ t('progress.title') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="status === 'missing' || missing" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <template v-else>
    <p role="status" class="sr-only">{{ notice }}</p>
    <EmptyState v-if="permissionsFailed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="loadPermissions">{{ t('error.retry') }}</AppButton></EmptyState>
    <p v-if="sprints.length" class="mb-4 max-w-prose">{{ t('sprint.closedAbout') }}</p>
    <div v-if="sprints.length" ref="list">
      <section v-for="{ sprint, counts } in sprints" :key="sprint.id" class="min-w-0 pb-8">
        <SprintHeader :sprint="sprint" :actions="actions" :report="`/projects/${project}/sprints/${sprint.id}`" @act="act($event, sprint)" />
        <EmptyState v-if="!counts.finished && !counts.unfinished" quiet :title="t('sprint.empty')" />
        <template v-else>
          <p class="mb-3">{{ t('sprint.counts', { ...counts }) }}</p>
          <ClosedSprintIssues :sprint="sprint" />
        </template>
      </section>
    </div>
    <LoadingSpinner v-if="status === 'loading'" />
    <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')">
      <AppButton @click="showMore(() => list, load)">{{ t('error.retry') }}</AppButton>
    </EmptyState>
    <EmptyState v-else-if="!sprints.length" :title="t('sprint.closedNone')" :text="t('sprint.closedNoneText')" />
    <AppButton v-else-if="!isLast" @click="showMore(() => list, load)">{{ t('activity.more') }}</AppButton>
  </template>
  <SprintDialog v-model:open="acting" :action="action" :sprint="chosen" :sprints="[]" :project="project" :board-id="0" :first="false" :without-finished="false" @done="acted" />
</template>
