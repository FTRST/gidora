<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError, showMore } from '../app/focus'
import { pageTitle } from '../app/title'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import ManagedBy from './ManagedBy.vue'
import { groupsProvider } from './provider'

const { t } = useI18n()
const route = useRoute()
const groupId = computed(() => String(route.params.id))
const group = ref<Schemas['ManagedGroup']>()
const provider = ref({ name: '', scim: false })
const members = ref<Schemas['UserDetails'][]>([])
const hasMore = ref(false)
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const list = useTemplateRef<HTMLElement>('list')
const query = ref('')
const found = ref<Schemas['Person'][]>([])
const person = ref('')
const busy = ref(false)
const error = ref('')
const message = ref('')
const options = computed(() => [
  { value: '', label: t(found.value.length ? 'groups.choose' : 'people.empty') },
  ...found.value.map(({ user }) => ({ value: user.accountId ?? '', label: `${user.displayName} (${user.emailAddress})` })),
])
let latest = 0

async function load(more = false) {
  const mine = ++latest
  const id = groupId.value
  if (!more) status.value = 'loading'
  try {
    const [all, page, decides] = await Promise.all([
      api.GET('/rest/gidora/1/group'),
      api.GET('/rest/api/3/group/member', { params: { query: { groupId: id, includeInactiveUsers: true, startAt: more ? members.value.length : 0, maxResults: 50 } } }),
      groupsProvider(),
    ])
    if (mine !== latest) return
    provider.value = decides
    group.value = all.data?.find((g) => g.groupId === id)
    if (page.response.status === 404 || all.data && !group.value) status.value = 'missing'
    else if (!group.value || !page.data?.values) status.value = 'failed'
    else {
      members.value = more ? members.value.concat(page.data.values) : page.data.values
      hasMore.value = !page.data.isLast
      status.value = 'ready'
    }
  } catch {
    if (mine === latest) status.value = 'failed'
  }
}
watch(groupId, () => {
  message.value = error.value = person.value = ''
  void load()
}, { immediate: true })
watch(() => group.value?.name, (name) => { pageTitle.value = name ?? '' }, { immediate: true })

let search = 0
watch(query, async (text) => {
  const mine = ++search
  try {
    const { data } = await api.GET('/rest/gidora/1/people', { params: { query: { query: text, startAt: 0, maxResults: 20 } } })
    if (mine !== search) return
    found.value = data ?? []
    if (!found.value.some((p) => p.user.accountId === person.value)) person.value = ''
  } catch {
    if (mine === search) found.value = []
  }
}, { immediate: true })

async function change(accountId: string, name: string, add: boolean) {
  if (busy.value) return
  error.value = message.value = ''
  if (!accountId) {
    error.value = 'groups.choose'
    return focusError('#group-person')
  }
  busy.value = true
  const path = '/rest/api/3/group/user'
  const params = { query: { groupId: groupId.value } }
  try {
    const { response } = add ? await api.POST(path, { params, body: { accountId } })
      : await api.DELETE(path, { params: { query: { ...params.query, accountId } } })
    // Someone else may have removed the person already.
    if (response.ok || !add && response.status === 404) {
      message.value = t(add ? 'groups.added' : 'groups.removed', { name })
      person.value = ''
      await load()
      if (!add) void catchFocus(() => document.querySelector('main h1'))
    } else error.value = 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
const add = () => change(person.value, found.value.find((p) => p.user.accountId === person.value)?.user.displayName ?? '', true)
</script>

<template>
  <PageHeader :title="group?.name ?? t('groups.group')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/groups">{{ t('groups.title') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="status === 'missing'" :title="t('groups.missing')" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load()">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!group" />
  <div v-else class="max-w-3xl">
    <p v-if="group.builtIn" class="mb-4 max-w-prose">{{ t('groups.builtIn') }}</p>
    <div v-else-if="group.managed" class="mb-4 max-w-prose wrap-anywhere">
      <ManagedBy class="font-bold" :provider="provider.name" />
      <p>{{ t(provider.scim ? 'groups.managedScim' : 'groups.managedText') }}</p>
    </div>
    <form v-else id="group-person" class="mb-6" novalidate @submit.prevent="add">
      <FormField :label="t('people.find')"><TextInput v-model="query" type="search" dir="auto" autocomplete="off" /></FormField>
      <FormField :label="t('members.person')" :error="error === 'groups.choose' ? t(error) : ''"><SelectInput v-model="person" dir="auto" :options="options" /></FormField>
      <AppButton type="submit" variant="primary">{{ t('groups.addPerson') }}</AppButton>
    </form>
    <p role="status" class="font-bold wrap-anywhere">{{ message }}</p>
    <p role="alert" class="font-bold text-accent">{{ error && error !== 'groups.choose' ? t(error) : '' }}</p>
    <h2 class="my-3 text-lg">{{ t('groups.members') }}</h2>
    <EmptyState v-if="!members.length" quiet :title="t('groups.empty')" />
    <ul v-else ref="list">
      <li v-for="m in members" :key="m.accountId" class="flex flex-wrap items-center gap-2 border-t border-hair py-2 wrap-anywhere">
        <p class="min-w-0 grow"><bdi :id="`member-${m.accountId}`">{{ m.displayName }}</bdi> · <bdi>{{ m.emailAddress }}</bdi><template v-if="!m.active"> · {{ t('people.inactive') }}</template></p>
        <AppButton v-if="!group.builtIn && !group.managed" :aria-describedby="`member-${m.accountId}`" @click="change(m.accountId ?? '', m.displayName ?? '', false)">{{ t('groups.removePerson') }}</AppButton>
      </li>
    </ul>
    <AppButton v-if="hasMore" @click="showMore(() => list, () => load(true))">{{ t('activity.more') }}</AppButton>
  </div>
</template>
