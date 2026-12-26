<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { pageTitle } from '../app/title'
import { useRoleName } from '../issues/names'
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
import PersonPicker from './PersonPicker.vue'
import SchemeGrants from './SchemeGrants.vue'
import { canHold, grantKinds, leadRole, permissionGroups, schemePath, useHolders, usePermissionNames, type Grant, type Scheme } from './schemes'

type Action = 'schemes.edit' | 'schemes.give' | 'schemes.take'
const { t } = useI18n()
const route = useRoute()
const label = usePermissionNames()
const roleName = useRoleName()
const { roles, fields, loadHolders, holderName } = useHolders()
const id = computed(() => Number(route.params.id) || 0)
const scheme = ref<Scheme>()
const grants = computed(() => scheme.value?.permissions ?? [])
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
let latest = 0

async function load() {
  const mine = ++latest
  status.value = 'loading'
  try {
    const { data, response } = await api.GET(schemePath, { params: { path: { schemeId: id.value }, query: { expand: 'permissions' } } })
    if (data) await loadHolders(data.permissions ?? [], true)
    if (mine !== latest) return
    scheme.value = data as Scheme | undefined
    status.value = data ? 'ready' : response.status === 404 ? 'missing' : 'failed'
  } catch {
    if (mine === latest) status.value = 'failed'
  }
}
watch(id, load, { immediate: true })
watch(() => scheme.value?.name, (name) => { pageTitle.value = name ?? '' }, { immediate: true })

const open = ref(false)
const action = ref<Action>('schemes.edit')
const busy = ref(false)
const error = ref('')
const fieldError = ref('')
const name = ref('')
const description = ref('')
const taken = ref<Grant>()
const kind = ref<string>('projectRole')
const role = ref('')
const group = ref('')
const person = ref('')
const field = ref('')
const groups = ref<Schemas['ManagedGroup'][]>()
const checked = ref<Record<string, boolean>>({})
const kindName: Record<typeof grantKinds[number], string> = {
  userCustomField: 'schemes.people', projectRole: 'members.role', group: 'groups.group', user: 'members.person', projectLead: 'access.lead', reporter: 'workflow.reporter', assignee: 'workflow.assignee',
}
const kinds = computed(() => grantKinds.map((value) => ({ value, label: t(kindName[value]) })))
const roleOptions = computed(() => [{ value: '', label: t('schemes.chooseRole') },
  ...roles.value.filter((r) => String(r.id) !== leadRole).map((r) => ({ value: String(r.id), label: roleName(r) }))])
const groupOptions = computed(() => [{ value: '', label: t('groups.chooseGroup') }, ...(groups.value ?? []).map((g) => ({ value: g.groupId, label: g.name }))])
const fieldOptions = computed(() => [{ value: '', label: t(fields.value.length ? 'schemes.chooseField' : 'schemes.noFields') }, ...fields.value])
const holder = computed(() => ({ userCustomField: field.value, projectRole: role.value, group: group.value, user: person.value })[kind.value])
const holds = (key: string) => grants.value.some((g) => g.permission === key && g.holder?.type === kind.value && (g.holder.value ?? '') === (holder.value ?? ''))
const chosen = computed(() => Object.keys(checked.value).filter((key) => checked.value[key] && canHold(kind.value, key) && !holds(key)))
const dirty = computed(() => action.value === 'schemes.edit' ? name.value !== scheme.value?.name || description.value !== scheme.value.description
  : action.value === 'schemes.give' && !!(role.value || group.value || person.value || field.value || chosen.value.length))
watch([kind, role, group, person, field], () => { fieldError.value = error.value = '' })

async function start(what: Action, grant?: Grant) {
  if (busy.value) return
  action.value = what
  taken.value = grant
  name.value = scheme.value?.name ?? ''
  description.value = scheme.value?.description ?? ''
  kind.value = 'projectRole'
  role.value = group.value = person.value = field.value = error.value = fieldError.value = ''
  checked.value = {}
  open.value = true
  if (what !== 'schemes.give') return
  try {
    groups.value = (await api.GET('/rest/gidora/1/group')).data
  } catch {
    groups.value = undefined
  }
  if (!groups.value) error.value = 'issue.loadChoicesFailed'
}

const missingHolder: Record<string, string> = { userCustomField: 'schemes.chooseField', projectRole: 'schemes.chooseRole', group: 'groups.chooseGroup', user: 'groups.choose' }
async function save() {
  const now = scheme.value
  if (!now || busy.value) return
  error.value = fieldError.value = ''
  const body = { name: now.name, version: now.version, description: now.description, permissions: grants.value }
  if (action.value === 'schemes.edit') {
    body.name = name.value.trim()
    body.description = description.value
    if (!isName(body.name)) fieldError.value = 'project.nameWrong'
  } else if (action.value === 'schemes.give') {
    if (holder.value === '') fieldError.value = missingHolder[kind.value]!
    else if (!chosen.value.length) error.value = 'schemes.choosePermission'
    const target = kind.value === 'userCustomField' ? { parameter: field.value } : { value: holder.value }
    body.permissions = grants.value.concat(chosen.value.map(permission => ({ permission, holder: { type: kind.value, ...target } })))
  } else body.permissions = grants.value.filter((g) => g.id !== taken.value?.id)
  if (fieldError.value) return focusError('#scheme')
  if (error.value) return
  busy.value = true
  try {
    const { data, error: problem, response } = await api.PUT(schemePath, { params: { path: { schemeId: now.id }, query: { expand: 'permissions' } }, body })
    if (data) {
      scheme.value = data as Scheme
      open.value = false
      void catchFocus(() => document.querySelector('main h1'))
      // The change is saved even if this can't name a new holder.
      await loadHolders(data.permissions ?? [], true).catch(() => {})
    } else if ((problem as Schemas['ErrorCollection'] | undefined)?.errors?.name) fieldError.value = 'schemes.taken'
    else if (response.status === 400 && kind.value === 'userCustomField') fieldError.value = 'fields.conflict'
    else error.value = response.status === 409 ? 'schemes.conflict' : response.status === 404 ? 'schemes.missing' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
  if (fieldError.value) void focusError('#scheme')
}
</script>

<template>
  <PageHeader :plain="!!scheme" :title="scheme?.name ?? t('schemes.one')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/permissions">{{ t('schemes.title') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="status === 'missing'" :title="t('schemes.missing')" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="status === 'loading' || !scheme" />
  <div v-else class="max-w-3xl">
    <p v-if="scheme.description" class="mb-3 whitespace-pre-line wrap-anywhere"><bdi>{{ scheme.description }}</bdi></p>
    <p v-if="scheme.default">{{ t('schemes.default') }}</p>
    <p>{{ t('schemes.projects', { count: scheme.projects }) }}</p>
    <p class="mb-3 max-w-prose">{{ t('schemes.always') }}</p>
    <div class="flex flex-wrap gap-2">
      <AppButton variant="primary" @click="start('schemes.give')">{{ t('schemes.give') }}</AppButton>
      <AppButton @click="start('schemes.edit')">{{ t('schemes.edit') }}</AppButton>
    </div>
    <SchemeGrants heading="h2" editable :grants="grants" :holder-name="holderName" @take="start('schemes.take', $event)" />
  </div>
  <AppDialog v-model:open="open" :title="t(action)" :dirty="dirty">
    <form id="scheme" novalidate class="wrap-anywhere" @submit.prevent="save">
      <fieldset :disabled="busy" class="min-w-0">
        <template v-if="action === 'schemes.edit'">
          <FormField :label="t('project.name')" :error="fieldError && t(fieldError)"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
          <FormField :label="t('issue.description')"><TextArea v-model="description" /></FormField>
        </template>
        <p v-else-if="action === 'schemes.take'"><span class="font-bold">{{ label(taken?.permission ?? '') }}</span> · <bdi>{{ taken && holderName(taken) }}</bdi></p>
        <template v-else>
          <FormField :label="t('schemes.holder')"><SelectInput v-model="kind" :options="kinds" /></FormField>
          <FormField v-if="kind === 'projectRole'" :label="t('members.role')" :error="fieldError && t(fieldError)"><SelectInput v-model="role" dir="auto" :options="roleOptions" /></FormField>
          <FormField v-else-if="kind === 'group'" :label="t('groups.group')" :error="fieldError && t(fieldError)"><SelectInput v-model="group" dir="auto" :options="groupOptions" /></FormField>
          <FormField v-else-if="kind === 'userCustomField'" :label="t('schemes.field')" :hint="t('schemes.warning')" :error="fieldError && t(fieldError)">
            <SelectInput v-model="field" dir="auto" :options="fieldOptions" />
          </FormField>
          <PersonPicker v-else-if="kind === 'user'" v-model="person" :error="fieldError && t(fieldError)" />
          <fieldset v-for="g in permissionGroups" :key="g.title" class="mt-4 min-w-0 border-t border-rule">
            <legend class="pe-3 text-lg font-bold">{{ t(g.title) }}</legend>
            <CheckBox v-for="key in g.keys" :key="key" :model-value="holds(key) || !!checked[key] && canHold(kind, key)" @update:model-value="checked[key] = $event"
              :disabled="holds(key) || !canHold(kind, key)" :label="label(key)" :hint="label(key, true)" />
          </fieldset>
        </template>
      </fieldset>
    </form>
    <template #footer="{ close }">
      <p role="alert" class="grow font-bold text-accent wrap-anywhere">{{ error && t(error) }}</p>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="scheme" :variant="action === 'schemes.take' ? 'danger' : 'primary'">{{ t(action === 'schemes.edit' ? 'action.save' : action) }}</AppButton>
    </template>
  </AppDialog>
</template>
