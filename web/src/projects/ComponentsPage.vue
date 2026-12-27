<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { all } from '../fields/fields'
import { useChoices, type Option } from '../issues/choices'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { usePermissions } from './permissions'

type Component = Schemas['ComponentWithIssueCount']
type Rule = NonNullable<Schemas['ProjectComponent']['assigneeType']>
const { t, n } = useI18n()
const { nobody, people } = useChoices()
const route = useRoute()
const project = computed(() => String(route.params.key))
const { can, failed: permissionsFailed, missing: gone, pending, loadPermissions } = usePermissions('projectKey', () => project.value)
const manage = computed(() => can('ADMINISTER_PROJECTS'))
const items = ref<Component[]>()
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')

const empty = { name: '', description: '', lead: '', rule: 'UNASSIGNED' }
type Draft = typeof empty
const open = ref(false)
const removing = ref(false)
const chosen = ref<Component>()
const draft = ref<Draft>({ ...empty })
const before = ref<Draft>({ ...empty })
/** Which component the issues of a deleted one get. */
const next = ref('')
const errors = ref<Partial<Draft>>({})
const error = ref('')
const leads = ref<Option[]>([])
const leadsFailed = ref(false)
const title = computed(() => 'component.' + (removing.value ? 'delete' : chosen.value ? 'edit' : 'add'))
const dirty = computed(() => removing.value ? !!next.value : JSON.stringify(draft.value) !== JSON.stringify(before.value))
const others = computed(() => [{ value: '', label: t('component.noReplacement') },
  ...items.value?.filter((c) => c.id !== chosen.value?.id).map((c) => ({ value: c.id!, label: c.name! })) ?? []])
const rules = computed(() => [
  { value: 'UNASSIGNED', label: t('issue.nobody') },
  { value: 'COMPONENT_LEAD', label: t('component.toLead') },
  { value: 'PROJECT_LEAD', label: t('component.toProjectLead') },
])
// A project has no default assignee here, so that rule means nobody.
const ruleOf = (item?: Component) => item?.assigneeType === 'PROJECT_DEFAULT' ? 'UNASSIGNED' : item?.assigneeType ?? 'UNASSIGNED'
let busy = false

async function load() {
  const wanted = project.value
  try {
    const found = await all<Component>((startAt) => api.GET('/rest/api/3/project/{projectIdOrKey}/component', {
      params: { path: { projectIdOrKey: wanted }, query: { startAt, maxResults: 100 } },
    }))
    if (wanted !== project.value) return
    items.value = found
    status.value = 'ready'
  } catch (problem) {
    if (wanted === project.value) status.value = problem instanceof Response && problem.status === 404 ? 'missing' : 'failed'
  }
}
function reload() {
  status.value = 'loading'
  void load()
}
watch(project, () => {
  open.value = false
  reload()
}, { immediate: true })

async function loadLeads() {
  leadsFailed.value = false
  const lead = chosen.value?.lead
  leads.value = [nobody(), ...(lead ? [{ value: lead.accountId!, label: lead.displayName! }] : [])]
  const item = chosen.value
  const found = await people(project.value, lead)
  if (!open.value || item !== chosen.value) return
  if (found) leads.value = found
  else leadsFailed.value = true
}

function start(item?: Component, remove = false) {
  if (busy) return
  chosen.value = item
  removing.value = remove
  draft.value = item ? { name: item.name ?? '', description: item.description ?? '', lead: item.lead?.accountId ?? '', rule: ruleOf(item) } : { ...empty }
  before.value = { ...draft.value }
  next.value = error.value = ''
  errors.value = {}
  open.value = true
  if (!remove) void loadLeads()
}

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
function check() {
  const { name, description, lead, rule } = draft.value
  const text = name.trim()
  return {
    ...((!text || [...text].length > 255) && { name: t('component.nameWrong') }),
    ...(items.value?.some((c) => c.id !== chosen.value?.id && same(c.name ?? '', text)) && { name: t('component.nameTaken') }),
    ...([...description].length > 32767 && { description: t('issue.descriptionTooLong') }),
    ...(rule === 'COMPONENT_LEAD' && !lead && { lead: t('component.leadMissing') }),
  }
}

const path = '/rest/api/3/component/{id}'
function send() {
  const id = chosen.value?.id
  if (removing.value) return api.DELETE(path, { params: { path: { id: id! }, query: next.value ? { moveIssuesTo: next.value } : {} } })
  const { name, description, lead, rule } = draft.value
  const body = {
    name: name.trim(), description, leadAccountId: lead,
    // Another program can have set the rule that is shown as nobody. It stays.
    ...(rule !== before.value.rule || !id ? { assigneeType: rule as Rule } : {}),
  }
  return id ? api.PUT(path, { params: { path: { id } }, body }) : api.POST('/rest/api/3/component', { body: { ...body, project: project.value } })
}

async function submit() {
  if (busy) return
  error.value = ''
  errors.value = removing.value ? {} : check()
  if (Object.keys(errors.value).length) return focusError('#component-form')
  busy = true
  try {
    const { response, error: problem } = await send()
    if (response.ok) {
      await load()
      open.value = false
      void catchFocus(() => document.getElementById('component-' + chosen.value?.id) ?? document.querySelector('main h1'))
      return
    }
    const refused = (problem as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    if (refused.name) errors.value.name = t('component.nameTaken')
    if (refused.leadAccountId) errors.value.lead = t('component.leadGone')
    if (Object.keys(errors.value).length) void focusError('#component-form')
    else error.value = response.status === 404 ? 'component.changed' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}

const search = (id?: string) => ({ path: '/search', query: { jql: `component = ${id}` } })
</script>

<template>
  <PageHeader :title="t('issue.components')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project}`">{{ t('issue.project') }}</RouterLink>
    <AppButton v-if="manage && status === 'ready'" @click="start()">{{ t('component.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="status === 'missing' || gone" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <EmptyState v-else-if="status === 'failed' || permissionsFailed" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="reload(); loadPermissions()">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <LoadingSpinner v-else-if="pending || status === 'loading'" />
  <EmptyState v-else-if="!items?.length" :title="t('component.none')" :text="t(manage ? 'component.about' : 'component.noneText')" />
  <section v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('component.about') }}</p>
    <ul>
      <li v-for="item in items" :key="item.id" class="border-t border-hair py-4">
        <h2 :id="'component-' + item.id" tabindex="-1" dir="auto" class="text-lg tracking-normal normal-case">{{ item.name }}</h2>
        <p v-if="item.description" dir="auto" class="whitespace-pre-line">{{ item.description }}</p>
        <dl class="mt-1 text-sm">
          <div class="flex flex-wrap gap-x-2"><dt class="text-muted">{{ t('component.lead') }}</dt><dd><bdi>{{ item.lead?.displayName ?? t('issue.nobody') }}</bdi></dd></div>
          <div class="flex flex-wrap gap-x-2"><dt class="text-muted">{{ t('component.rule') }}</dt><dd><bdi>{{ item.assignee?.displayName ?? t('issue.nobody') }}</bdi></dd></div>
        </dl>
        <p v-if="!item.isAssigneeTypeValid" class="mt-1 text-sm font-bold">{{ t(item.assignee ? 'component.unavailable' : 'component.withoutLead') }}</p>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <RouterLink class="inline-flex min-h-11 items-center pe-2 font-bold text-accent underline" :aria-describedby="'component-' + item.id" :to="search(item.id)">{{ t('component.issues', { count: n(item.issueCount ?? 0) }) }}</RouterLink>
          <template v-if="manage">
            <AppButton :aria-describedby="'component-' + item.id" @click="start(item)">{{ t('component.edit') }}</AppButton>
            <AppButton :aria-describedby="'component-' + item.id" @click="start(item, true)">{{ t('action.delete') }}</AppButton>
          </template>
        </div>
      </li>
    </ul>
  </section>
  <AppDialog v-model:open="open" :title="t(title)" :dirty="dirty">
    <form v-if="open" id="component-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <template v-if="removing">
        <p class="font-bold"><bdi>{{ chosen?.name }}</bdi></p>
        <p class="mb-4">{{ t('component.deleteText', { count: n(chosen?.issueCount ?? 0) }) }}</p>
        <FormField v-if="others.length > 1" :label="t('component.replacement')"><SearchInput v-model="next" :options="others" /></FormField>
      </template>
      <template v-else>
        <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="draft.name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="draft.description" dir="auto" /></FormField>
        <FormField :label="t('component.lead')" :hint="leadsFailed ? t('issue.loadChoicesFailed') : undefined" :error="errors.lead"><SearchInput v-model="draft.lead" people :options="leads" /></FormField>
        <FormField :label="t('component.rule')" :hint="t('component.ruleHint')"><SelectInput v-model="draft.rule" :options="rules" /></FormField>
      </template>
      <p role="alert" class="text-accent">{{ error && t(error) }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="component-form" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
