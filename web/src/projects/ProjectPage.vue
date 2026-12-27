<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import ArchiveDialog from '../archive/ArchiveDialog.vue'
import ArchiveNotice from '../archive/ArchiveNotice.vue'
import { archiveProject } from '../archive/archive'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import { useChoices } from '../issues/choices'
import { useMembers } from './members'
import { usePermissions } from './permissions'
import ProjectFiles from './ProjectFiles.vue'
import ProjectGroups from './ProjectGroups.vue'
import ProjectMembers from './ProjectMembers.vue'
import ProjectTypes from './ProjectTypes.vue'
import ProjectNotificationScheme from '../notifications/ProjectNotificationScheme.vue'
import ProjectPriorities from './ProjectPriorities.vue'
import ProjectPermissions from '../permissions/ProjectPermissions.vue'
import ProjectSecurity from '../permissions/ProjectSecurity.vue'
import ProjectWorkflow from '../workflows/ProjectWorkflow.vue'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import InlineEdit from '../ui/InlineEdit.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { isKey, isName } from './rules'

// A project's settings. Administrators change them, members can read them.
const PATH = '/rest/api/3/project/{projectIdOrKey}'
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { person } = useChoices()

type Status = 'loading' | 'ready' | 'missing' | 'failed'
const status = ref<Status>('loading')
const project = ref<Schemas['Project']>({})
const projectId = () => status.value === 'ready' ? project.value.id : undefined
const { roles, groups, members, failed, missing, loadMembers } = useMembers(projectId)
const { can, failed: permissionsFailed, missing: gone, loadPermissions } = usePermissions('projectId', projectId)
watch([missing, gone], ([missing, gone]) => {
  if (missing || gone) status.value = 'missing'
})
function reload() {
  void loadMembers()
  void loadPermissions()
}
const manage = computed(() => can('ADMINISTER_PROJECTS'))
const wanted = computed(() => String(route.params.key))
let latest = 0
async function load(quiet = false) {
  const mine = ++latest
  if (!quiet) status.value = 'loading'
  let result: Status = 'failed'
  try {
    const { data, response } = await api.GET(PATH, { params: { path: { projectIdOrKey: wanted.value } } })
    if (mine !== latest) return
    if (data) {
      project.value = data
      result = 'ready'
    } else if (response.status === 404) result = 'missing'
  } catch {
    if (mine !== latest) return
  }
  status.value = result
  if (result === 'ready') await followKey()
}
/** Keeps the address on the current key, after a change or an old link. */
async function followKey() {
  if (project.value.key && project.value.key !== wanted.value) await router.replace(`/projects/${project.value.key}`)
}
watch(wanted, (key) => {
  if (status.value !== 'ready' || key !== project.value.key) void load()
}, { immediate: true })

watch([status, () => project.value.name, () => route.path], () => {
  pageTitle.value = status.value === 'ready' ? (project.value.name ?? '') : ''
})
// The heading had focus while the page was loading. Its replacement takes it.
watch(status, async () => {
  const hadFocus = document.activeElement?.tagName === 'H1'
  await nextTick()
  if (hadFocus) document.querySelector<HTMLElement>('main h1')?.focus({ preventScroll: true })
})

const draft = ref({ name: '', key: '', description: '', lead: '' })
async function store(body: Schemas['UpdateProjectDetails']): Promise<string | undefined> {
  try {
    const { data, error } = await api.PUT(PATH, { params: { path: { projectIdOrKey: project.value.id ?? '' } }, body })
    if (data) {
      project.value = data
      return
    }
    if ((error as { errors?: Record<string, string> } | undefined)?.errors?.projectKey) return t('project.keyTaken')
  } catch {
    // Said below, like any other failure.
  }
  return t('issue.saveFailed')
}
const saveName = async () => (isName(draft.value.name.trim()) ? store({ name: draft.value.name.trim() }) : t('project.nameWrong'))
const saveDescription = () => store({ description: draft.value.description })
const saveLead = () => store({ leadAccountId: draft.value.lead })
async function saveKey() {
  const key = draft.value.key.trim().toUpperCase()
  return isKey(key) ? store({ key }) : t('project.keyWrong')
}

const leads = computed(() => members.value?.filter(m => m.active || m.accountId === project.value.lead?.accountId).map(person) ?? [])
const archiving = ref(false)
const away = ref(true)
function startArchiving(put: boolean) {
  away.value = put
  archiving.value = true
}
async function archived() {
  await load(true)
  void loadPermissions()
  void catchFocus(() => document.querySelector<HTMLElement>('[data-archived]') ?? document.querySelector<HTMLElement>('main h1'))
}

/** Only administrators get something to save with, so only they see pencils. */
const ifAllowed = <T,>(save: T) => (manage.value ? save : undefined)
</script>

<template>
  <template v-if="status !== 'ready'">
    <PageHeader :title="status === 'missing' ? t('project.notFound') : wanted" />
    <LoadingSpinner v-if="status === 'loading'" />
    <p v-else-if="status === 'missing'" class="max-w-prose">{{ t('project.notFoundText') }}</p>
    <EmptyState v-else :title="t('error.title')" :text="t('error.text')"><AppButton @click="load()">{{ t('error.retry') }}</AppButton></EmptyState>
  </template>

  <article v-else class="grid max-w-3xl gap-4">
    <p v-if="route.query.accessLost === '1'" role="status" class="font-bold">{{ t('security.lost') }}</p>
    <ArchiveNotice v-if="project.archived" :at="project.archivedDate" :by="project.archivedBy?.displayName" :can-restore="project.properties?.canRestore === true" @restore="startArchiving(false)">
      {{ t('archive.projectReadOnly') }}
    </ArchiveNotice>
    <InlineEdit :label="t('project.name')" :save="ifAllowed(saveName)" @start="draft.name = project.name ?? ''">
      <template #heading><PageHeader plain :title="project.name ?? ''" /></template>
      <template #editor><TextInput v-model="draft.name" dir="auto" autocomplete="off" /></template>
    </InlineEdit>
    <div class="flex flex-wrap gap-x-6">
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/board', query: { project: project.key } }">{{ t('nav.board') }}</RouterLink>
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project.key}/components`">{{ t('issue.components') }}</RouterLink>
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project.key}/versions`">{{ t('version.title') }}</RouterLink>
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project.key}/archived`">{{ t('archive.issues') }}</RouterLink>
      <RouterLink v-if="manage" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project.key}/rules`">{{ t('automation.title') }}</RouterLink>
    </div>
    <InlineEdit :label="t('project.key')" :hint="t('project.keyChangeHint')" :save="ifAllowed(saveKey)" @start="draft.key = project.key ?? ''" @saved="followKey">
      <bdi class="font-bold">{{ project.key }}</bdi>
      <template #editor><TextInput v-model="draft.key" dir="ltr" autocomplete="off" autocapitalize="characters" class="uppercase" /></template>
    </InlineEdit>
    <InlineEdit :label="t('project.lead')" :hint="t('project.leadHint')" :save="members && ifAllowed(saveLead)" @start="draft.lead = project.lead?.accountId ?? ''" @saved="reload">
      <bdi>{{ project.lead?.displayName }}</bdi>
      <template #editor><SelectInput dir="auto" v-model="draft.lead" :options="leads" /></template>
    </InlineEdit>
    <InlineEdit :label="t('issue.description')" :save="ifAllowed(saveDescription)" @start="draft.description = project.description ?? ''">
      <template #heading><h2 class="flex min-h-11 items-center text-lg">{{ t('issue.description') }}</h2></template>
      <p v-if="project.description" dir="auto" class="whitespace-pre-line wrap-anywhere">{{ project.description }}</p>
      <p v-else class="text-muted">{{ t('issue.none') }}</p>
      <template #editor><TextArea v-model="draft.description" /></template>
    </InlineEdit>
    <ProjectTypes v-if="project.id" :key="'types-' + project.id" :types="project.issueTypes ?? []" :project="project.id" :fixed="project.archived" @changed="project = { ...project, issueTypes: $event }" />
    <ProjectPriorities v-if="project.id" :key="'priorities-' + project.id" :project="project.id" />
    <ProjectWorkflow v-if="project.id" :key="project.id" :project="project.id" :fixed="project.archived" @missing="status = 'missing'" />
    <ProjectPermissions v-if="project.id && manage" :key="project.id" :project="project.id" @changed="reload" />
    <ProjectSecurity v-if="project.id && manage" :key="'security-' + project.id" :project="project.id" />
    <ProjectNotificationScheme v-if="project.id && manage" :key="'notifications-' + project.id" :project="project.id" />
    <ProjectFiles v-if="project.id && manage" :key="'files-' + project.id" :project="project.id" />
    <EmptyState v-if="failed || permissionsFailed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="reload">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!members" />
    <template v-else>
      <ProjectMembers :all="roles" :project="project.id ?? ''" :lead="project.lead?.accountId" :members="members" :manage="manage" @changed="reload" />
      <ProjectGroups :all="roles" :project="project.id ?? ''" :groups="groups" :manage="manage" @changed="reload" />
    </template>
    <div v-if="manage && !project.archived" class="mt-4"><AppButton @click="startArchiving(true)">{{ t('archive.startProject') }}</AppButton></div>
    <ArchiveDialog v-model:open="archiving" :title="t(away ? 'archive.startProject' : 'archive.restoreProject')" :away="away" :run="() => archiveProject(project.id ?? '', away)" @done="archived">
      <p><bdi class="font-bold">{{ project.name }}</bdi> · <bdi>{{ project.key }}</bdi></p>
      <p>{{ t(away ? 'archive.startProjectText' : 'archive.restoreProjectText') }}</p>
    </ArchiveDialog>
  </article>
</template>
