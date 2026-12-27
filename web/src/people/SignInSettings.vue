<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus, focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import AppButton from '../ui/AppButton.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import Provisioning from './Provisioning.vue'

const { t } = useI18n()
const { formatTime } = useDates()
const path = '/rest/gidora/1/sign-in-settings'
const saved = ref<Schemas['SignInSettings']>()
/** Domains by the ID of the provider that they trust. */
const domains = ref<Record<string, string>>({})
const decides = ref('')
const source = ref<string>('signIn')
const access = ref<Schemas['Provisioning'][]>()
type Mapping = { key: number; name: string; group: string }
const mappings = ref<Mapping[]>([])
const admins = ref('')
const groups = ref<Schemas['ManagedGroup'][]>([])
let lastKey = 0
const passwords = ref(true)
const failed = ref(false)
const busy = ref(false)
const message = ref('')
const wrong = ref('')
const tried = ref(false)
// Settings can still name a provider that isn't set up any more.
const isolate = (name: string) => `\u2068${name}\u2069`
const withGone = (settings: Schemas['SignInSettings'], ids: string[]) => [
  ...settings.providers.map((p) => ({ ...p, name: isolate(p.name) })),
  ...[...new Set(ids)].filter((id) => !settings.providers.some((p) => p.id === id)).map((id) => ({ id, name: t('signIn.gone', { name: isolate(id) }) })),
]
const trusted = computed(() => saved.value ? withGone(saved.value, saved.value.accountDomains.map((d) => d.provider)) : [])
const text = (settings: Schemas['SignInSettings']) => Object.fromEntries(withGone(settings, settings.accountDomains.map((d) => d.provider))
  .map(({ id }) => [id, settings.accountDomains.filter((d) => d.provider === id).map((d) => d.domain).join('\n')]))
// Until something depends on it, the first provider is as good as one that isn't set up.
const decider = ({ groupsProvider, groups, administratorGroups, providers }: Schemas['SignInSettings']) =>
  groups.length || administratorGroups.length || providers.some((p) => p.id === groupsProvider) ? groupsProvider : providers[0]?.id ?? groupsProvider
const deciders = computed(() => saved.value ? withGone(saved.value, [decider(saved.value)]).map((p) => ({ value: p.id, label: p.name })) : [])
const deciderGone = computed(() => !saved.value?.providers.some((p) => p.id === decides.value))
// Only a provider with an access token can send its groups at any time.
const sends = computed(() => !!access.value?.find((p) => p.id === decides.value)?.tokenCreated)
const problems = { missing: 'signIn.problemMissing', unusable: 'signIn.problemUnusable', userinfo: 'signIn.problemUserinfo', person: 'signIn.problemPerson' }
const trouble = computed(() => saved.value?.groupsSource === 'signIn' && (saved.value.groups.length || saved.value.administratorGroups.length) ? saved.value.providers.find((p) => p.id === saved.value?.groupsProvider && p.groupsProblem) : undefined)
const sources = computed(() => [{ value: 'signIn', label: t('signIn.sourceSignIn') }, { value: 'scim', label: t('signIn.sourceScim') }])
const rows = (settings: Schemas['SignInSettings']) => settings.groups.map((m) => [m.providerGroup, m.groupId])
useUnsaved(() => !!saved.value && (JSON.stringify(domains.value) !== JSON.stringify(text(saved.value)) || decides.value !== decider(saved.value) || source.value !== saved.value.groupsSource || passwords.value !== saved.value.passwords
  || admins.value !== saved.value.administratorGroups.join('\n')
  || JSON.stringify(mappings.value.map((m) => [m.name, m.group])) !== JSON.stringify(rows(saved.value))))
const choices = computed(() => [
  { value: '', label: t('groups.chooseGroup') },
  ...groups.value.filter((g) => !g.builtIn).map((g) => ({ value: g.groupId, label: g.name })),
])
// Without a provider, this page is still the way to give the groups back.
const usable = computed(() => !!saved.value && (!!saved.value.providers.length || !!saved.value.accountDomains.length || !saved.value.passwords || !!saved.value.groups.length || !!saved.value.administratorGroups.length))
// An entry without anything in it is left out.
const blank = (m: Mapping) => !m.name.trim() && !m.group
const nameWrong = (m: Mapping) => !blank(m) && (!m.name.trim() || [...m.name.trim()].length > 255)
const groupWrong = (m: Mapping) => !blank(m) && !m.group
// Only someone who came through the provider knows that it works.
const locked = computed(() => !!saved.value?.passwords && !saved.value.viaProvider)

async function load() {
  failed.value = false
  try {
    const [{ data }, all] = await Promise.all([api.GET(path), api.GET('/rest/gidora/1/group')])
    if (data && all.data) {
      groups.value = all.data
      saved.value = data
      domains.value = text(data)
      decides.value = decider(data)
      source.value = data.groupsSource
      passwords.value = data.passwords
      mappings.value = rows(data).map(([name = '', group = '']) => ({ key: ++lastKey, name, group }))
      admins.value = data.administratorGroups.join('\n')
    } else failed.value = true
  } catch {
    failed.value = true
  }
}
onMounted(load)

async function add() {
  mappings.value.push({ key: ++lastKey, name: '', group: '' })
  await nextTick()
  document.querySelector<HTMLElement>(`[data-mapping="${lastKey}"] input`)?.focus()
}
function remove(key: number) {
  mappings.value = mappings.value.filter((m) => m.key !== key)
  void catchFocus(() => document.querySelector('#mappings > button'))
}

async function save() {
  if (busy.value) return
  wrong.value = message.value = ''
  mappings.value = mappings.value.filter((m) => !blank(m))
  tried.value = true
  if (mappings.value.some((m) => nameWrong(m) || groupWrong(m))) return focusError('#sign-in-settings')
  busy.value = true
  try {
    const { response, error } = await api.PUT(path, { body: {
      passwords: passwords.value,
      accountDomains: Object.entries(domains.value).flatMap(([provider, list]) => list.split(/[\s,;]+/).filter(Boolean).map((domain) => ({ domain, provider }))),
      groupsProvider: decides.value,
      groupsSource: source.value === 'scim' ? 'scim' : 'signIn',
      groups: mappings.value.map((m) => ({ providerGroup: m.name.trim(), groupId: m.group })),
      administratorGroups: admins.value.split('\n').map((name) => name.trim()).filter(Boolean),
    } })
    if (response.ok) {
      tried.value = false
      await load()
      message.value = 'signIn.saved'
      // Without a provider, the form goes away with the last entry.
      void catchFocus(() => document.querySelector('main h1'))
    } else if (response.status === 400) {
      const { errors = {} } = (error ?? {}) as { errors?: Record<string, string> }
      // A group may have been deleted since the page was opened.
      if ('groups' in errors) message.value = 'signIn.groupsWrong'
      else {
        wrong.value = 'administratorGroups' in errors ? 'admins' : 'groupsSource' in errors ? 'source' : 'domains'
        void focusError('#sign-in-settings')
      }
    } else message.value = response.status === 409 ? 'signIn.allowFirst' : 'issue.saveFailed'
  } catch {
    message.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <PageHeader :title="t('signIn.settings')" />
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!saved" />
  <EmptyState v-else-if="!usable" :title="t('signIn.noProvider')" :text="t('signIn.noProviderText')" />
  <form v-else id="sign-in-settings" class="max-w-xl wrap-anywhere" novalidate @submit.prevent="save">
    <FormField v-for="p in trusted.length === 1 ? trusted : []" :key="p.id" :label="t('signIn.domains')" :hint="t('signIn.domainsHint')" :error="wrong === 'domains' ? t('signIn.domainsWrong') : ''">
      <TextArea v-model="domains[p.id]" />
    </FormField>
    <template v-if="trusted.length > 1">
      <h2 class="mb-3 text-lg">{{ t('signIn.domains') }}</h2>
      <p class="mb-2">{{ t('signIn.domainsHint') }}</p>
      <p class="mb-4">{{ t('signIn.domainsTrust') }}</p>
      <FormField v-for="p in trusted" :key="p.id" :label="t('signIn.domainsOf', { name: p.name })" :error="wrong === 'domains' ? t('signIn.domainsWrong') : ''">
        <TextArea v-model="domains[p.id]" />
      </FormField>
    </template>
    <CheckBox v-model="passwords" :disabled="locked" :label="t('signIn.allow')" :hint="t(locked ? 'signIn.allowFirst' : 'signIn.allowHint')" />
    <section id="mappings" class="my-6">
      <h2 class="mb-3 text-lg">{{ t('signIn.groups') }}</h2>
      <p class="mb-4">{{ t(source === 'scim' ? 'signIn.groupsScim' : 'signIn.groupsAbout') }}</p>
      <div v-if="trouble?.groupsProblem && trouble.groupsProblemAt" class="mb-4">
        <p class="font-bold">{{ t('scim.problem', { time: formatTime(trouble.groupsProblemAt) }) }}</p>
        <p>{{ t(problems[trouble.groupsProblem]) }}</p>
      </div>
      <FormField v-if="deciders.length > 1" :label="t('signIn.decides')" :hint="t(deciderGone ? 'signIn.decidesGone' : 'signIn.decidesHint')">
        <SelectInput v-model="decides" :options="deciders" />
      </FormField>
      <FormField v-if="sends || source === 'scim' || saved.groupsSource === 'scim'" :label="t('signIn.source')" :hint="access && !sends && source === 'scim' ? t('signIn.sourceGone') : ''" :error="wrong === 'source' ? t('signIn.sourceWrong') : ''">
        <SelectInput v-model="source" :options="sources" />
      </FormField>
      <p v-if="choices.length === 1" class="mb-4"><RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/groups">{{ t('groups.add') }}</RouterLink></p>
      <FormRow v-for="(m, i) in mappings" :key="m.key" :data-mapping="m.key" class="border-t border-hair pt-3">
        <FormField :label="t('signIn.providerGroup')" :error="tried && nameWrong(m) ? t('groups.nameWrong') : ''">
          <TextInput v-model="m.name" dir="auto" autocomplete="off" />
        </FormField>
        <FormField :label="t('signIn.ownGroup')" :error="tried && groupWrong(m) ? t('groups.chooseGroup') : ''">
          <SelectInput v-model="m.group" dir="auto" :options="choices" />
        </FormField>
        <FormActions><AppButton :aria-label="`${t('signIn.unmap')}, ${m.name || i + 1}`" @click="remove(m.key)">{{ t('signIn.unmap') }}</AppButton></FormActions>
      </FormRow>
      <AppButton @click="add">{{ t('signIn.map') }}</AppButton>
    </section>
    <FormField :label="t('signIn.admins')" :hint="t(source === 'scim' ? 'signIn.adminsHintScim' : 'signIn.adminsHint')" :error="wrong === 'admins' ? t('signIn.adminsWrong') : ''">
      <TextArea v-model="admins" />
    </FormField>
    <AppButton type="submit" variant="primary" class="mt-3">{{ t('action.save') }}</AppButton>
    <p role="status" class="mt-2">{{ message && t(message) }}</p>
  </form>
  <section v-if="saved?.providers.length && !failed" class="mt-10 max-w-xl wrap-anywhere">
    <h2 class="mb-3 text-lg">{{ t('signIn.onServer') }}</h2>
    <p class="mb-4">{{ t('signIn.onServerText') }}</p>
    <ul>
      <li v-for="p in saved.providers" :key="p.id" class="border-t border-hair py-4">
        <p class="font-bold"><bdi>{{ p.name }}</bdi></p>
        <p>{{ t('signIn.claim', { name: isolate(p.groupsClaim) }) }}</p>
        <p>{{ t(p.signOut ? 'signIn.signOutThere' : 'signIn.signOutHere') }}</p>
      </li>
    </ul>
  </section>
  <Provisioning v-if="saved && !failed" v-model="access" />
</template>
