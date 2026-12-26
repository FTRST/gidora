<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { pageTitle } from '../app/title'
import { useChoices, type Option } from '../issues/choices'
import { useSessionStore } from '../stores/session'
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
const session = useSessionStore()
const { person, people } = useChoices()

type Status = 'loading' | 'ready' | 'missing' | 'failed'
const status = ref<Status>('loading')
const project = ref<Schemas['Project']>({})
const wanted = computed(() => String(route.params.key))
let latest = 0
async function load() {
  const mine = ++latest
  status.value = 'loading'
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

const leads = ref<Option[]>([])
const leadsFailed = ref(false)
async function startLead() {
  const { lead, id } = project.value
  draft.value.lead = lead?.accountId ?? ''
  leads.value = lead ? [person(lead)] : []
  const all = await people(id ?? '', lead)
  leadsFailed.value = !all
  if (all) leads.value = all.filter((option) => option.value)
}
/** Only administrators get something to save with, so only they see pencils. */
const ifAllowed = <T,>(save: T) => (session.administrator ? save : undefined)
</script>

<template>
  <template v-if="status !== 'ready'">
    <PageHeader :title="status === 'missing' ? t('project.notFound') : wanted" />
    <LoadingSpinner v-if="status === 'loading'" />
    <p v-else-if="status === 'missing'" class="max-w-prose">{{ t('project.notFoundText') }}</p>
    <EmptyState v-else :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  </template>

  <article v-else class="grid max-w-3xl gap-4">
    <InlineEdit :label="t('project.name')" :save="ifAllowed(saveName)" @start="draft.name = project.name ?? ''">
      <template #heading><PageHeader plain :title="project.name ?? ''" /></template>
      <template #editor><TextInput v-model="draft.name" dir="auto" autocomplete="off" /></template>
    </InlineEdit>
    <RouterLink class="inline-flex min-h-11 items-center justify-self-start font-bold text-accent underline" :to="{ path: '/board', query: { project: project.key } }">{{ t('nav.board') }}</RouterLink>
    <InlineEdit :label="t('project.key')" :hint="t('project.keyChangeHint')" :save="ifAllowed(saveKey)" @start="draft.key = project.key ?? ''" @saved="followKey">
      <bdi class="font-bold">{{ project.key }}</bdi>
      <template #editor><TextInput v-model="draft.key" dir="ltr" autocomplete="off" autocapitalize="characters" class="uppercase" /></template>
    </InlineEdit>
    <InlineEdit :label="t('project.lead')" :hint="leadsFailed ? t('issue.loadChoicesFailed') : t('project.leadHint')" :save="ifAllowed(saveLead)" @start="startLead">
      <bdi>{{ project.lead?.displayName }}</bdi>
      <template #editor><SelectInput v-model="draft.lead" :options="leads" /></template>
    </InlineEdit>
    <InlineEdit :label="t('issue.description')" :save="ifAllowed(saveDescription)" @start="draft.description = project.description ?? ''">
      <template #heading><h2 class="flex min-h-11 items-center text-lg">{{ t('issue.description') }}</h2></template>
      <p v-if="project.description" dir="auto" class="whitespace-pre-line wrap-anywhere">{{ project.description }}</p>
      <p v-else class="text-muted">{{ t('issue.none') }}</p>
      <template #editor><TextArea v-model="draft.description" /></template>
    </InlineEdit>
  </article>
</template>
