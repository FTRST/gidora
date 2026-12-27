<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import { pageTitle } from '../app/title'
import { useRoleName } from '../issues/names'
import { isName } from '../projects/rules'
import { trashed } from '../projects/trash'
import TrashNotice from '../projects/TrashNotice.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import IconButton from '../ui/IconButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import LevelMapping from './LevelMapping.vue'
import PersonPicker from './PersonPicker.vue'
import { holderKinds, isolate, useHolders } from './schemes'
import { savePath, securityPath, type Security, type Level } from './security'

const { t } = useI18n()
const roleName = useRoleName()
const route = useRoute()
const router = useRouter()
const id = computed(() => Number(route.params.id))
const { roles, holderName, loadHolders } = useHolders()
const status = ref<'loading' | 'ready' | 'failed' | 'missing'>('loading')
const list = ref<Schemas['SecurityScheme'][]>([])
const current = ref<Security>()
const groups = ref<Schemas['ManagedGroup'][]>([])
const name = ref('')
const description = ref('')
const levels = ref<Level[]>([])
const removed = computed(() => current.value?.levels?.filter(l => !levels.value.some(v => v.id === l.id)) ?? [])
const mapping = ref<Record<string, string>>({})
const snapshot = () => JSON.stringify([name.value, description.value, levels.value])
const saved = ref('')
const submitted = ref(false)
const busy = ref(false)
const error = ref('')
const trash = ref('')
const nameError = ref('')
const deleting = ref(false)
useUnsaved(() => status.value === 'ready' && snapshot() !== saved.value)
let latest = 0

async function load() {
  const mine = ++latest
  status.value = 'loading'
  error.value = trash.value = nameError.value = name.value = description.value = ''
  levels.value = []
  current.value = undefined
  mapping.value = {}
  submitted.value = false
  pageTitle.value = ''
  try {
    if (route.params.id) {
      const { data, response } = await api.GET('/rest/api/3/issuesecurityschemes/{id}', { params: { path: { id: id.value } } })
      if (mine !== latest) return
      if (!data) {
        status.value = response.status === 404 ? 'missing' : 'failed'
        return
      }
      const scheme = data as Security
      const result = await api.GET('/rest/gidora/1/group')
      if (!result.data) throw new Error()
      await loadHolders(scheme.members.map(m => ({ holder: m.holder })))
      if (mine !== latest) return
      groups.value = result.data
      current.value = scheme
      name.value = pageTitle.value = scheme.name!
      description.value = scheme.description ?? ''
      levels.value = (scheme.levels ?? []).map(l => ({
        id: l.id, name: l.name!, description: l.description ?? '', isDefault: !!l.isDefault,
        members: scheme.members.filter(m => m.issueSecurityLevelId === l.id).map(m => m.holder),
      }))
    } else {
      const { data } = await api.GET(securityPath)
      if (mine !== latest) return
      if (!data) throw new Error()
      list.value = data.issueSecuritySchemes ?? []
    }
    saved.value = snapshot()
    status.value = 'ready'
  } catch {
    if (mine === latest) status.value = 'failed'
  }
}
watch(() => route.params.id, load, { immediate: true })

async function addLevel() {
  levels.value.push({ name: '', description: '', isDefault: false, members: [] })
  await nextTick()
  document.querySelector<HTMLInputElement>('#levels fieldset:last-child input')?.focus()
}
function makeDefault(level: Level, checked: boolean) {
  for (const l of levels.value) l.isDefault = l === level && checked
}
function levelError(l: Level) {
  if (!submitted.value) return ''
  if (!isName(l.name.trim())) return t('project.nameWrong')
  return levels.value.some(v => v !== l && v.name.trim().toLowerCase() === l.name.trim().toLowerCase()) ? t('schemes.taken') : ''
}

const open = ref(false)
const adding = ref<Level>()
const kind = ref<string>('projectRole')
const value = ref('')
const holderError = ref('')
const labels = { projectRole: 'members.role', group: 'groups.group', user: 'members.person', projectLead: 'access.lead', reporter: 'workflow.reporter', assignee: 'workflow.assignee' }
const kinds = computed(() => holderKinds.map(value => ({ value, label: t(labels[value]) })))
const roleOptions = computed(() => [{ value: '', label: t('schemes.chooseRole') }, ...roles.value.map(r => ({ value: String(r.id), label: roleName(r) }))])
const groupOptions = computed(() => [{ value: '', label: t('groups.chooseGroup') }, ...groups.value.map(g => ({ value: g.groupId, label: g.name }))])
watch(kind, () => { value.value = holderError.value = '' })
function start(l: Level) {
  adding.value = l
  kind.value = 'projectRole'
  value.value = holderError.value = ''
  open.value = true
}
async function addMember() {
  const members = adding.value!.members
  const type = kind.value
  if ((['projectRole', 'user', 'group'].includes(type) && !value.value) ||
    members.some(m => m.type === type && (m.value ?? '') === value.value)) {
    holderError.value = t('security.other')
    return focusError('#member')
  }
  const parameter = type === 'group' ? groups.value.find(g => g.groupId === value.value)?.name : value.value
  members.push({ type, ...(value.value && { value: value.value, parameter }) })
  open.value = false
  if (type === 'user') {
    try {
      await loadHolders(levels.value.flatMap(l => l.members.map(holder => ({ holder }))))
    } catch {
      error.value = 'issue.loadChoicesFailed'
    }
  }
}

async function save() {
  if (busy.value) return
  submitted.value = true
  error.value = trash.value = ''
  nameError.value = isName(name.value.trim()) ? '' : 'project.nameWrong'
  if (nameError.value || levels.value.some(levelError) || removed.value.some(l => !mapping.value[l.id!])) return focusError('#security')
  busy.value = true
  try {
    const s = current.value
    const result = s ? await api.PUT(savePath, { body: { schemeId: s.id, version: s.version, name: name.value,
      description: description.value, levels: levels.value, mapping: mapping.value } })
      : await api.POST(securityPath, { body: { name: name.value } })
    if (!result.response.ok) {
      if ((result.error as Schemas['ErrorCollection'] | undefined)?.errors?.name) nameError.value = 'schemes.taken'
      else if (!(trash.value = trashed(result.error))) error.value = result.response.status === 409 ? 'schemes.conflict' : 'issue.saveFailed'
      return focusError('#security')
    }
    saved.value = snapshot()
    await router.push(s ? '/people/security' : '/people/security/' + result.data!.id)
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
async function remove() {
  if (busy.value) return
  busy.value = true
  try {
    const { error: problem, response } = await api.DELETE('/rest/api/3/issuesecurityschemes/{schemeId}', { params: { path: { schemeId: String(id.value) } } })
    if (!response.ok) {
      trash.value = trashed(problem)
      error.value = trash.value ? '' : response.status === 409 ? 'schemes.inUse' : 'issue.saveFailed'
      return
    }
    deleting.value = false
    saved.value = snapshot()
    await router.push('/people/security')
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
const refocus = () => catchFocus(() => document.querySelector<HTMLElement>('#add-level'))
</script>

<template>
  <PageHeader :plain="!!current" :title="current?.name ?? t('security.title')">
    <RouterLink v-if="route.params.id" class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/security">{{ t('security.title') }}</RouterLink>
  </PageHeader>
  <LoadingSpinner v-if="status === 'loading'" />
  <EmptyState v-else-if="status === 'missing'" :title="t('security.missing')" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <form v-else id="security" class="max-w-3xl wrap-anywhere" @submit.prevent="save">
    <fieldset class="min-w-0" :disabled="busy">
      <FormRow>
        <FormField :label="t('security.name')" :error="nameError && t(nameError)"><TextInput v-model="name" dir="auto" /></FormField>
        <FormActions v-if="!current"><AppButton type="submit" variant="primary">{{ t('schemes.add') }}</AppButton></FormActions>
      </FormRow>
      <template v-if="!current">
        <EmptyState v-if="!list.length" :title="t('security.empty')" />
        <ul v-else>
          <li v-for="s in list" :key="s.id" class="border-t border-hair py-2">
            <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="'/people/security/' + s.id"><bdi>{{ s.name }}</bdi></RouterLink>
            <p v-if="s.description"><bdi>{{ s.description }}</bdi></p>
          </li>
        </ul>
      </template>
      <template v-else>
        <FormField :label="t('issue.description')"><TextArea v-model="description" dir="auto" /></FormField>
        <p class="mb-4 max-w-prose">{{ t('security.rule') }}</p>
        <p v-if="!levels.length">{{ t('security.noLevels') }}</p>
        <div id="levels">
          <fieldset v-for="(l, n) in levels" :key="l.id ?? n" class="my-4 min-w-0 border-t border-rule py-3">
            <legend class="pe-2 font-bold"><bdi>{{ l.name || t('issue.security') }}</bdi></legend>
            <FormField :label="t('security.levelName')" :error="levelError(l)"><TextInput v-model="l.name" dir="auto" /></FormField>
            <FormField :label="t('issue.description')"><TextArea v-model="l.description" dir="auto" /></FormField>
            <CheckBox :label="t('security.default')" :model-value="l.isDefault" @update:model-value="makeDefault(l, $event)" />
            <p v-if="!l.members.length" class="mb-3">{{ t('security.admins') }}</p>
            <ul>
              <li v-for="(holder, index) in l.members" :key="index" class="flex items-center gap-2">
                <bdi class="min-w-0">{{ holderName({ holder }) }}</bdi>
                <IconButton icon="close" :label="t('security.remove', { name: holderName({ holder }) })" @click="l.members.splice(index, 1); refocus()" />
              </li>
            </ul>
            <div class="flex flex-wrap gap-2">
              <AppButton @click="start(l)">{{ t('members.add') }}</AppButton>
              <AppButton v-if="!l.id || Number(l.id) !== current.defaultSecurityLevelId" :aria-label="t('action.deleteNamed', { name: isolate(l.name) })" @click="levels.splice(n, 1); refocus()">{{ t('action.delete') }}</AppButton>
            </div>
          </fieldset>
        </div>
        <LevelMapping v-model="mapping" :removed="removed" :choices="levels" :submitted="submitted" />
        <div class="mt-4 flex flex-wrap gap-2">
          <AppButton id="add-level" @click="addLevel">{{ t('security.add') }}</AppButton>
          <AppButton @click="error = trash = ''; deleting = true">{{ t('schemes.delete') }}</AppButton>
          <AppButton type="submit" variant="primary">{{ t('action.save') }}</AppButton>
        </div>
      </template>
      <p v-if="error && !deleting" role="alert" class="text-accent">{{ t(error) }}</p>
      <TrashNotice v-if="!deleting" :projects="trash" />
    </fieldset>
  </form>
  <AppDialog v-model:open="open" :title="t('members.add')" :dirty="!!value">
    <form id="member" @submit.prevent="addMember">
      <FormField :label="t('security.member')" :error="holderError"><SelectInput v-model="kind" :options="kinds" /></FormField>
      <FormField v-if="kind === 'projectRole'" :label="t('members.role')"><SelectInput v-model="value" :options="roleOptions" /></FormField>
      <FormField v-else-if="kind === 'group'" :label="t('groups.group')"><SelectInput v-model="value" :options="groupOptions" /></FormField>
      <PersonPicker v-else-if="kind === 'user'" v-model="value" />
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="member" variant="primary">{{ t('members.add') }}</AppButton>
    </template>
  </AppDialog>
  <AppDialog v-model:open="deleting" :title="t('schemes.delete')">
    <p><bdi>{{ current?.name }}</bdi></p>
    <p v-if="error" role="alert" class="text-accent">{{ t(error) }}</p>
    <TrashNotice :projects="trash" />
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="danger" @click="remove">{{ t('action.delete') }}</AppButton>
    </template>
  </AppDialog>
</template>
