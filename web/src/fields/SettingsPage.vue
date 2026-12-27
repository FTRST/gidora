<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import CustomControl from '../issues/CustomControl.vue'
import { timeZone, type Draft } from '../issues/customFields'
import { useNames } from '../issues/names'
import NotFoundPage from '../pages/NotFoundPage.vue'
import { isolate } from '../permissions/schemes'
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
import { asCustom, emptyValue, holdsPeople, toAction, toDraft, useActionText, type ActionNames } from '../workflows/actions'
import { all, choicesIn, failure, fields, hasChoices, inMoves, kind, settingsOf, valid, type Choice, type Field, type Settings } from './fields'

// Where a field exists and what new issues start with. Most fields have one entry, for all projects.
const { t, locale } = useI18n()
const route = useRoute()
const translate = useNames()
const field = ref<Field>()
const list = ref<Settings[]>([])
const choices = ref<Record<string, Choice[]>>({})
const shared = ref(new Set<string>())
const associated = ref<string[]>([])
const projects = ref<{ id: string; name: string }[]>([])
const types = ref<{ id: string; name: string }[]>([])
const failed = ref(false)
const missing = ref(false)
const id = computed(() => String(route.params.id))
let latest = 0

async function load() {
  const mine = latest
  failed.value = false
  try {
    const [found] = await fields(false, id.value)
    if (mine !== latest) return
    if (!found || found.id !== id.value) {
      missing.value = true
      return
    }
    const [settings, everyProject, { data: everyType }, used] = await Promise.all([
      settingsOf(found.id),
      all<Schemas['Project']>((startAt) => api.GET('/rest/api/3/project/search', { params: { query: { startAt, maxResults: 100, orderBy: 'name', status: ['live', 'archived'] } } })),
      api.GET('/rest/api/3/issuetype'),
      all<Schemas['FieldProjectAssociation']>(startAt => api.GET('/rest/api/3/field/{fieldId}/association/project', {
        params: { path: { fieldId: found.id }, query: { startAt, maxResults: 100 } },
      })),
    ])
    if (!everyType) throw new Error()
    const assigned = new Set<string>()
    for (let n = 0; n < everyProject.length; n += 100) {
      const projectId = everyProject.slice(n, n + 100).map(p => Number(p.id))
      const { data, response } = await api.GET('/rest/api/3/config/fieldschemes/projects', { params: { query: { projectId, maxResults: 100 } } })
      if (!data?.values) throw response
      for (const v of data.values) if (v.schemeId! > 1) assigned.add(String(v.projectId))
    }
    const options = hasChoices(found) ? await Promise.all(settings.map(async (s) => [s.id!, await choicesIn(found.id, s.id!)] as const)) : []
    if (mine !== latest) return
    shared.value = assigned
    associated.value = used.map(v => v.projectId!)
    projects.value = everyProject.map((p) => ({ id: p.id ?? '', name: isolate(`${isolate(p.name)} (${p.key})`) }))
    types.value = everyType.map((x) => ({ id: x.id ?? '', name: translate('type', x.name) }))
    choices.value = Object.fromEntries(options)
    list.value = settings
    field.value = found
  } catch (e) {
    if (mine !== latest) return
    field.value = undefined
    if (e instanceof Response && [403, 404].includes(e.status)) missing.value = true
    else failed.value = true
  }
}
watch(id, () => {
  latest++
  field.value = undefined
  open.value = missing.value = busy.value = false
  void load()
})
watch(() => missing.value ? t('notFound.title') : field.value ? field.value.name + ' · ' + t('fields.settings') : '', (value) => {
  pageTitle.value = value
})

// A default value is stored and shown like the value of an action.
const type = computed(() => field.value ? kind(field.value) : '')
const names = (options?: Choice[]): ActionNames =>
  ({ priorities: [], people: {}, fields: [{ key: id.value, name: field.value?.name ?? '', kind: type.value, trashed: false, options }] })
const text = useActionText(() => names(Object.values(choices.value).flat()))
const general = computed(() => list.value.find((s) => !s.projectIds))
const namesOf = (ids: string[], from: { id: string; name: string }[]) => ids.map((x) => from.find((p) => p.id === x)?.name ?? x).join(' · ')
const generalLabel = computed(() => shared.value.size ? 'fields.withoutList' : list.value.length > 1 ? 'fields.otherProjects' : 'fields.allProjects')
const places = (s: Settings) => s.projectIds ? namesOf(s.projectIds, projects.value) || t('fields.noProjects') : t(generalLabel.value)

const open = ref(false)
const busy = ref(false)
const chosen = ref<Settings>()
const removing = ref(false)
const name = ref('')
const some = ref({ projects: false, types: false })
const picked = ref({ projects: [] as string[], types: [] as string[] })
const value = ref<Draft>('')
const errors = ref<{ name?: string; projects?: string; types?: string; value?: string }>({})
const error = ref('')
const flows = ref('')
let before = ''
const snapshot = () => JSON.stringify([name.value, some.value, some.value.projects && picked.value.projects.toSorted(), some.value.types && picked.value.types.toSorted(), value.value])
const dirty = computed(() => open.value && !removing.value && snapshot() !== before)
const offered = computed(() => (choices.value[chosen.value?.id ?? ''] ?? []).filter((o) => !o.disabled))
const hasDefault = computed(() => !holdsPeople(type.value))
const starting = computed(() => hasDefault.value && (!type.value.endsWith('select') || offered.value.length > 0 || !!chosen.value?.defaultValue))
const custom = computed(() => asCustom(names(offered.value).fields[0]!))
const hint = computed(() => type.value === 'datetime' ? t('custom.timeZone', { zone: timeZone(value.value) }) : type.value === 'textarea' ? t('actions.plainText') : undefined)
const scopes = (all: string, only: string) => [{ value: '', label: t(all) }, { value: 'some', label: t(only) }]
/** The other settings that a project has already. */
const taken = (project: string) => list.value.find((s) => s !== chosen.value && s.projectIds?.includes(project))

function start(settings?: Settings, remove = false) {
  if (busy.value) return
  chosen.value = settings
  removing.value = remove
  name.value = settings?.name ?? ''
  some.value = { projects: !!settings?.projectIds || (!settings && !!general.value), types: !!settings?.issueTypeIds.length }
  picked.value = { projects: [...settings?.projectIds ?? []], types: [...settings?.issueTypeIds ?? []] }
  value.value = settings?.defaultValue
    ? toDraft({ ruleKey: 'system:update-field', parameters: { field: id.value, mode: 'replace', value: settings.defaultValue } }, names(), text.named).value
    : emptyValue(type.value)
  errors.value = {}
  error.value = flows.value = ''
  before = snapshot()
  open.value = true
}

function toggle(key: 'projects' | 'types', item: string, on: boolean) {
  picked.value[key] = on ? [...picked.value[key], item] : picked.value[key].filter((x) => x !== item)
  delete errors.value[key]
}

/** The text of the default value. An unfinished one leaves an error. */
function defaultText() {
  const draft = value.value
  if (!starting.value || (Array.isArray(draft) ? !draft.length : typeof draft !== 'string' || !draft.trim())) return ''
  const old = chosen.value?.defaultValue
  const { action, error: wrong } = toAction({ what: 'replace', field: id.value, value: draft }, names(offered.value), locale.value, old)
  if (wrong) errors.value.value = t(wrong)
  return action?.parameters.value ?? ''
}

async function focusWrong() {
  await nextTick()
  document.querySelector<HTMLElement>('#settings-form :is([aria-invalid=true], [data-wrong] input:enabled)')?.focus()
}

async function submit() {
  if (busy.value) return
  errors.value = {}
  error.value = flows.value = ''
  const path = { fieldId: id.value }
  const contextId = chosen.value?.id ?? ''
  let body: Settings | undefined
  if (!removing.value) {
    if (!valid(name.value)) errors.value.name = t('filter.invalid')
    if (some.value.projects && !picked.value.projects.length) errors.value.projects = t('fields.chooseProject')
    if (some.value.types && !picked.value.types.length) errors.value.types = t('fields.chooseType')
    body = {
      name: name.value, projectIds: some.value.projects ? picked.value.projects : null,
      issueTypeIds: some.value.types ? picked.value.types : [], defaultValue: defaultText(),
    }
    if (Object.keys(errors.value).length) return focusWrong()
  }
  const mine = latest
  busy.value = true
  try {
    const { response, error: problem, data } = !body
      ? await api.DELETE('/rest/api/3/field/{fieldId}/context/{contextId}', { params: { path: { ...path, contextId: Number(contextId) } } })
      : chosen.value
        ? await api.PUT('/rest/gidora/1/field/{fieldId}/context/{contextId}', { params: { path: { ...path, contextId } }, body })
        : await api.POST('/rest/gidora/1/field/{fieldId}/context', { params: { path }, body })
    if (mine !== latest) return
    if (response.ok) {
      const saved = body && (contextId || (data as Settings | undefined)?.id)
      await load()
      if (mine !== latest) return
      open.value = false
      void catchFocus(() => document.getElementById('settings-' + saved) ?? document.querySelector('main h1'))
      return
    }
    const refused = (problem as Schemas['ErrorCollection'] | undefined)?.errors
    if (response.status === 400 && refused?.name) errors.value.name = t('fields.nameTaken')
    else if (response.status === 400 && refused?.defaultValue) errors.value.value = t('issue.refused')
    else if ((flows.value = inMoves(problem))) error.value = 'actions.choiceInUse'
    else if (response.status === 409) error.value = 'fields.inList'
    else error.value = failure(response.status)
    void focusWrong()
  } catch {
    if (mine === latest) error.value = 'issue.saveFailed'
  } finally {
    if (mine === latest) busy.value = false
  }
}
void load()
</script>

<template>
  <NotFoundPage v-if="missing" />
  <template v-else>
    <PageHeader :title="t('fields.settings')">
      <RouterLink to="/fields" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('fields.title') }}</RouterLink>
      <AppButton v-if="field" @click="start()">{{ t('fields.addSettings') }}</AppButton>
    </PageHeader>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!field" />
    <section v-else class="max-w-3xl wrap-anywhere">
      <h2 class="mb-3 text-xl tracking-normal normal-case"><bdi>{{ field.name }}</bdi> · <bdi>{{ field.id }}</bdi></h2>
      <h3>{{ t('fields.usedIn') }}</h3>
      <div v-if="associated.length" class="mb-3 flex flex-wrap gap-x-4">
        <RouterLink v-for="p in associated" :key="p" :to="{ path: '/fields/projects', query: { project: p } }" class="inline-flex min-h-11 max-w-full items-center font-bold text-accent underline">
          <bdi>{{ namesOf([p], projects) }}</bdi>
        </RouterLink>
      </div>
      <p v-else class="mb-3">{{ t('fields.noProjects') }}</p>
      <p class="mb-3">{{ t(shared.size ? 'fields.sharedHint' : 'fields.settingsHint') }}</p>
      <ul>
        <li v-for="s in list" :key="s.id" class="border-t border-hair py-4">
          <h3 :id="'settings-' + s.id" tabindex="-1" class="font-bold tracking-normal normal-case"><bdi>{{ s.name }}</bdi></h3>
          <dl>
            <div><dt class="inline text-muted">{{ t('nav.projects') }}: </dt><dd class="inline">{{ places(s) }}</dd></div>
            <div><dt class="inline text-muted">{{ t('fields.types') }}: </dt><dd class="inline">{{ s.issueTypeIds.length ? namesOf(s.issueTypeIds, types) : t('fields.allTypes') }}</dd></div>
            <div v-if="hasDefault"><dt class="inline text-muted">{{ t('fields.default') }}: </dt><dd class="inline">{{ s.defaultValue ? text.value(id, s.defaultValue) : t('issue.none') }}</dd></div>
          </dl>
          <div class="mt-2 flex flex-wrap gap-2">
            <AppButton :aria-describedby="'settings-' + s.id" @click="start(s)">{{ t('fields.editSettings') }}</AppButton>
            <RouterLink v-if="hasChoices(field)" :to="{ path: '/fields/' + field.id, query: { context: s.id } }" :aria-describedby="'settings-' + s.id" class="inline-flex min-h-11 items-center px-2 font-bold text-accent underline">{{ t('fields.choices') }}</RouterLink>
            <AppButton v-if="list.length > 1" :aria-describedby="'settings-' + s.id" @click="start(s, true)">{{ t('action.delete') }}</AppButton>
          </div>
        </li>
      </ul>
    </section>
  </template>
  <AppDialog v-model:open="open" :title="t(removing ? 'fields.deleteSettings' : chosen ? 'fields.editSettings' : 'fields.addSettings')" :dirty="dirty">
    <form id="settings-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <template v-if="removing">
        <p class="mb-3 font-bold"><bdi>{{ chosen?.name }}</bdi></p>
        <p>{{ t(general && general !== chosen ? 'fields.fallBack' : 'fields.fallAway') }}</p>
      </template>
      <template v-else>
        <FormField :label="t('project.name')" :error="errors.name"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
        <FormField v-if="!general || general === chosen" :label="t('nav.projects')">
          <SelectInput :model-value="some.projects ? 'some' : ''" :options="scopes(generalLabel, 'fields.someProjects')" @update:model-value="some.projects = !!$event" />
        </FormField>
        <fieldset v-if="some.projects" class="mb-4 min-w-0" :data-wrong="!!errors.projects || undefined" :aria-describedby="errors.projects && 'projects-error'">
          <legend class="font-bold">{{ t('fields.pickProjects') }}</legend>
          <CheckBox v-for="p in projects" :key="p.id" :label="p.name" :hint="shared.has(p.id) ? t('fields.shared') : taken(p.id) && t('fields.projectTaken', { name: isolate(taken(p.id)!.name) })" :disabled="shared.has(p.id) || !!taken(p.id)"
            :model-value="picked.projects.includes(p.id)" @update:model-value="toggle('projects', p.id, $event)" />
          <p id="projects-error" role="alert" class="text-sm font-bold text-accent">{{ errors.projects }}</p>
        </fieldset>
        <FormField :label="t('fields.types')">
          <SelectInput :model-value="some.types ? 'some' : ''" :options="scopes('fields.allTypes', 'fields.someTypes')" @update:model-value="some.types = !!$event" />
        </FormField>
        <fieldset v-if="some.types" class="mb-4 min-w-0" :data-wrong="!!errors.types || undefined" :aria-describedby="errors.types && 'types-error'">
          <legend class="font-bold">{{ t('fields.pickTypes') }}</legend>
          <CheckBox v-for="x in types" :key="x.id" :label="x.name" :model-value="picked.types.includes(x.id)" @update:model-value="toggle('types', x.id, $event)" />
          <p id="types-error" role="alert" class="text-sm font-bold text-accent">{{ errors.types }}</p>
        </fieldset>
        <FormField v-if="starting" :label="t('fields.default')" :hint="hint" :error="errors.value">
          <TextArea v-if="type === 'textarea'" :model-value="value as string" @update:model-value="value = $event" />
          <CustomControl v-else v-model="value" :field="custom" :members="[]" />
        </FormField>
        <p v-else-if="hasDefault" class="text-sm text-muted">{{ t('fields.defaultLater') }}</p>
      </template>
      <p role="alert" class="text-accent">{{ error && t(error) }} <bdi>{{ flows }}</bdi></p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="settings-form" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
