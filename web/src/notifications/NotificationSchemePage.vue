<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { pageTitle } from '../app/title'
import { useRoleName } from '../issues/names'
import PersonPicker from '../permissions/PersonPicker.vue'
import { useHolders } from '../permissions/schemes'
import { isName } from '../projects/rules'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { eventsOf, linesOf, recipientKinds, schemeEvents, useRecipients, type Line, type NotificationScheme, type RecipientKind } from './schemes'
import SchemeRecipients from './SchemeRecipients.vue'

type Action = 'schemes.edit' | 'told.add' | 'told.remove'
const path = '/rest/api/3/notificationscheme/{id}'
const { t } = useI18n()
const route = useRoute()
const roleName = useRoleName()
const recipientName = useRecipients()
const { roles, fields, loadHolders } = useHolders()
const id = computed(() => Number(route.params.id) || 0)
const scheme = ref<NotificationScheme>()
const lines = computed(() => linesOf(scheme.value))
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const projects = ref<Schemas['Project'][]>([])
const projectsFailed = ref(false)
const moreProjects = computed(() => (scheme.value?.projects.length ?? 0) > projects.value.length)
let latest = 0

const read = (scheme: number) => api.GET(path, { params: { path: { id: scheme }, query: { expand: 'all' } } })
async function load() {
  const mine = ++latest
  status.value = 'loading'
  projects.value = []
  try {
    const { data, response } = await read(id.value)
    if (mine !== latest) return
    scheme.value = data as NotificationScheme | undefined
    status.value = data ? 'ready' : response.status === 404 ? 'missing' : 'failed'
    if (data) void loadProjects()
  } catch {
    if (mine === latest) status.value = 'failed'
  }
}
watch(id, load, { immediate: true })
watch(() => scheme.value?.name, (name) => { pageTitle.value = name ?? '' }, { immediate: true })

/** Names the next projects that use the scheme. */
async function loadProjects() {
  const mine = latest
  const from = projects.value.length
  const next = scheme.value?.projects.slice(from, from + 50) ?? []
  projectsFailed.value = false
  if (!next.length) return
  try {
    const { data } = await api.GET('/rest/api/3/project/search', { params: { query: { id: next, maxResults: 50 } } })
    if (mine !== latest) return
    if (data?.values?.length) projects.value = [...projects.value.slice(0, from), ...data.values]
    else projectsFailed.value = true
  } catch {
    if (mine === latest) projectsFailed.value = true
  }
}

const open = ref(false)
const action = ref<Action>('schemes.edit')
const busy = ref(false)
const error = ref('')
const fieldError = ref('')
const name = ref('')
const description = ref('')
const removed = ref<Line>()
const kind = ref<RecipientKind>('CurrentAssignee')
const role = ref('')
const group = ref('')
const person = ref('')
const field = ref('')
const groups = ref<Schemas['ManagedGroup'][]>()
const checked = ref<Record<number, boolean>>({})
const kinds = computed(() => Object.entries(recipientKinds).map(([value, text]) => ({ value, label: t(text) })))
const roleOptions = computed(() => [{ value: '', label: t('schemes.chooseRole') }, ...roles.value.map((r) => ({ value: String(r.id), label: roleName(r) }))])
// A request names a group by its name, as published.
const groupOptions = computed(() => [{ value: '', label: t('groups.chooseGroup') }, ...(groups.value ?? []).map((g) => ({ value: g.name, label: g.name }))])
const fieldOptions = computed(() => [{ value: '', label: t(fields.value.length ? 'schemes.chooseField' : 'schemes.noFields') }, ...fields.value])
/** What says who is meant, and nothing for those that need no more words. */
const parameter = computed(() => ({ ProjectRole: role.value, Group: group.value, User: person.value, UserCustomField: field.value } as Partial<Record<RecipientKind, string>>)[kind.value])
const tells = (event: number) => lines.value.some((l) => l.event === event && l.recipient.notificationType === kind.value && (l.recipient.parameter ?? '') === (parameter.value ?? ''))
const chosen = computed(() => schemeEvents.filter(({ id }) => checked.value[id] && !tells(id)))
const dirty = computed(() => action.value === 'schemes.edit' ? name.value !== scheme.value?.name || description.value !== (scheme.value.description ?? '')
  : action.value === 'told.add' && !!(role.value || group.value || person.value || field.value || chosen.value.length))
watch([kind, role, group, person, field], () => { fieldError.value = error.value = '' })

async function start(what: Action, line?: Line) {
  if (busy.value) return
  action.value = what
  removed.value = line
  name.value = scheme.value?.name ?? ''
  description.value = scheme.value?.description ?? ''
  kind.value = 'CurrentAssignee'
  role.value = group.value = person.value = field.value = error.value = fieldError.value = ''
  checked.value = {}
  open.value = true
  if (what !== 'told.add') return
  try {
    const [found] = await Promise.all([api.GET('/rest/gidora/1/group'), loadHolders([], true)])
    groups.value = found.data
  } catch {
    groups.value = undefined
  }
  if (!groups.value) error.value = 'issue.loadChoicesFailed'
}

const nobody: Partial<Record<RecipientKind, string>> = { ProjectRole: 'schemes.chooseRole', Group: 'groups.chooseGroup', User: 'groups.choose', UserCustomField: 'schemes.chooseField' }
async function save() {
  const now = scheme.value
  if (!now || busy.value) return
  error.value = fieldError.value = ''
  const body: { version: number; name?: string; description?: string; notificationSchemeEvents?: ReturnType<typeof eventsOf> } = { version: now.version }
  if (action.value === 'schemes.edit') {
    body.name = name.value.trim()
    body.description = description.value
    if (!isName(body.name)) fieldError.value = 'project.nameWrong'
  } else if (action.value === 'told.add') {
    if (parameter.value === '') fieldError.value = nobody[kind.value]!
    else if (!chosen.value.length) error.value = 'told.choose'
    const recipient = { notificationType: kind.value, parameter: parameter.value }
    body.notificationSchemeEvents = eventsOf([...lines.value, ...chosen.value.map(({ id }) => ({ event: id, recipient }))])
  } else body.notificationSchemeEvents = eventsOf(lines.value.filter((l) => l.recipient.id !== removed.value?.recipient.id))
  if (fieldError.value) return focusError('#notification-scheme')
  if (error.value) return
  busy.value = true
  try {
    const { error: problem, response } = await api.PUT(path, { params: { path: { id: String(now.id) } }, body })
    if (response.ok) {
      open.value = false
      void catchFocus(() => document.querySelector('main h1'))
      const { data } = await read(now.id)
      if (data) scheme.value = data as NotificationScheme
      else status.value = 'failed'
    } else if ((problem as Schemas['ErrorCollection'] | undefined)?.errors?.name) fieldError.value = 'schemes.taken'
    else error.value = response.status === 409 ? 'schemes.conflict' : response.status === 404 ? 'told.missing' : response.status === 400 && action.value === 'told.add' ? 'fields.conflict' : 'issue.saveFailed'
  } catch {
    if (open.value) error.value = 'issue.saveFailed'
    else status.value = 'failed'
  } finally {
    busy.value = false
  }
  if (fieldError.value) void focusError('#notification-scheme')
}
</script>

<template>
  <PageHeader :plain="!!scheme" :title="scheme?.name ?? t('told.one')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/notifications">{{ t('told.title') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="status === 'missing'" :title="t('told.missing')" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="status === 'loading' || !scheme" />
  <div v-else class="max-w-3xl">
    <p v-if="scheme.description" class="mb-3 whitespace-pre-line wrap-anywhere"><bdi>{{ scheme.description }}</bdi></p>
    <p v-if="scheme.default">{{ t('schemes.default') }}</p>
    <p class="max-w-prose">{{ t('told.own') }}</p>
    <p class="mb-3 max-w-prose">{{ t('told.limit') }}</p>
    <div class="mb-3 flex flex-wrap gap-2">
      <AppButton variant="primary" @click="start('told.add')">{{ t('told.add') }}</AppButton>
      <AppButton @click="start('schemes.edit')">{{ t('schemes.edit') }}</AppButton>
    </div>
    <h2 class="text-lg">{{ t('told.who') }}</h2>
    <SchemeRecipients editable :lines="lines" @remove="start('told.remove', $event)" />
    <h2 class="mt-4 text-lg">{{ t('schemes.projects', { count: scheme.projects.length }) }}</h2>
    <ul class="wrap-anywhere">
      <li v-for="p in projects" :key="p.id"><RouterLink class="inline-flex min-h-11 items-center text-accent underline" :to="`/projects/${p.key}`"><bdi>{{ p.name }}</bdi></RouterLink></li>
    </ul>
    <p v-if="projectsFailed" role="alert" class="font-bold text-accent">{{ t('error.text') }}</p>
    <AppButton v-if="projectsFailed || (projects.length && moreProjects)" @click="loadProjects">{{ t(projectsFailed ? 'error.retry' : 'activity.more') }}</AppButton>
  </div>
  <AppDialog v-model:open="open" :title="t(action)" :dirty="dirty">
    <form id="notification-scheme" novalidate class="wrap-anywhere" @submit.prevent="save">
      <fieldset :disabled="busy" class="min-w-0">
        <template v-if="action === 'schemes.edit'">
          <FormField :label="t('project.name')" :error="fieldError && t(fieldError)"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
          <FormField :label="t('issue.description')"><TextArea v-model="description" /></FormField>
        </template>
        <p v-else-if="action === 'told.remove'">
          <span class="font-bold">{{ t(schemeEvents.find((e) => e.id === removed?.event)?.text ?? 'told.who') }}</span> · <bdi>{{ removed && recipientName(removed.recipient) }}</bdi>
        </p>
        <template v-else>
          <FormField :label="t('told.recipient')"><SelectInput :model-value="kind" :options="kinds" @update:model-value="kind = $event as RecipientKind" /></FormField>
          <FormField v-if="kind === 'ProjectRole'" :label="t('members.role')" :error="fieldError && t(fieldError)"><SelectInput v-model="role" dir="auto" :options="roleOptions" /></FormField>
          <FormField v-else-if="kind === 'Group'" :label="t('groups.group')" :error="fieldError && t(fieldError)"><SelectInput v-model="group" dir="auto" :options="groupOptions" /></FormField>
          <FormField v-else-if="kind === 'UserCustomField'" :label="t('schemes.field')" :error="fieldError && t(fieldError)"><SelectInput v-model="field" dir="auto" :options="fieldOptions" /></FormField>
          <PersonPicker v-else-if="kind === 'User'" v-model="person" :error="fieldError && t(fieldError)" />
          <fieldset class="mt-4 min-w-0 border-t border-rule">
            <legend class="pe-3 text-lg font-bold">{{ t('webhook.events') }}</legend>
            <CheckBox v-for="event in schemeEvents" :key="event.id" :model-value="tells(event.id) || !!checked[event.id]" @update:model-value="checked[event.id] = $event"
              :disabled="tells(event.id)" :label="t(event.text)" :hint="event.hint && t(event.hint)" />
          </fieldset>
        </template>
      </fieldset>
    </form>
    <template #footer="{ close }">
      <p role="alert" class="grow font-bold text-accent wrap-anywhere">{{ error && t(error) }}</p>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="notification-scheme" :variant="action === 'told.remove' ? 'danger' : 'primary'">{{ t(action === 'schemes.edit' ? 'action.save' : action) }}</AppButton>
    </template>
  </AppDialog>
</template>
