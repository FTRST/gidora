<script setup lang="ts">
import { nextTick, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import TextInput from '../ui/TextInput.vue'

type Access = Schemas['Provisioning']
/** The providers, and which of them may manage accounts here. */
const list = defineModel<Access[]>()
const { t } = useI18n()
const { formatTime } = useDates()
const path = '/rest/gidora/1/provisioning'
const address = location.origin + '/rest/gidora/1/scim/v2'
const problems = {
  address: 'scim.problemAddress', domain: 'scim.problemDomain', administrator: 'scim.problemAdministrator',
  request: 'scim.problemRequest', server: 'scim.problemServer',
}
const failed = ref(false)
async function load() {
  failed.value = false
  try {
    const { data } = await api.GET(path)
    if (data) list.value = data
    failed.value = !data
  } catch {
    failed.value = true
  }
}
onMounted(load)

const chosen = ref<Access>()
const busy = ref(false)
const actionFailed = ref(false)
const canCopy = !!navigator.clipboard // only on HTTPS and on this computer
const copied = ref('')
async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    copied.value = text
  } catch {
    // Not allowed. The text can still be selected.
  }
}

const creating = ref(false)
const replacing = ref(false)
const keepOld = ref(true)
const token = ref('')
const result = useTemplateRef<HTMLElement>('result')
function startCreating(provider: Access) {
  if (busy.value) return
  chosen.value = provider
  replacing.value = !!provider.tokenCreated
  keepOld.value = true
  token.value = copied.value = ''
  actionFailed.value = false
  creating.value = true
}
async function create() {
  if (busy.value || !chosen.value) return
  busy.value = true
  actionFailed.value = false
  try {
    const { data } = await api.POST(`${path}/{providerId}/token`, { params: { path: { providerId: chosen.value.id } }, body: { keepOld: replacing.value && keepOld.value } })
    if (data) {
      token.value = data.token
      void load()
      // The button that had focus is gone, so go to the token, ready to copy.
      await nextTick()
      result.value?.querySelector('input')?.select()
    } else actionFailed.value = true
  } catch {
    actionFailed.value = true
  }
  busy.value = false
}

const removing = ref(false)
const release = ref(false)
function startRemoving(provider: Access) {
  if (busy.value) return
  chosen.value = provider
  // Without a token, its accounts are all that is left to give back.
  release.value = !provider.tokenCreated
  actionFailed.value = false
  removing.value = true
}
async function remove() {
  if (busy.value || !chosen.value) return
  const { id } = chosen.value
  busy.value = true
  actionFailed.value = false
  try {
    const { response } = await api.DELETE(`${path}/{providerId}`, { params: { path: { providerId: id }, query: { release: release.value } } })
    // 404: someone else was faster, which is just as good.
    if (response.ok || response.status === 404) {
      removing.value = false
      await load()
      // The button may be gone, and so may a provider that isn't set up any more.
      void catchFocus(() => document.getElementById(`scim-${id}`) ?? document.querySelector<HTMLElement>('main h1'))
    } else actionFailed.value = true
  } catch {
    actionFailed.value = true
  }
  busy.value = false
}
const removeLabel = (provider?: Access) => t(provider?.tokenCreated ? 'scim.remove' : 'people.release')
</script>

<template>
  <!-- A token that is shown only once must not go away with the list. -->
  <EmptyState v-if="failed && !creating && !removing" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!list" />
  <section v-else-if="list.length" class="mt-10 max-w-xl wrap-anywhere">
    <h2 class="mb-3 text-lg">{{ t('scim.title') }}</h2>
    <p class="mb-4">{{ t('scim.about') }}</p>
    <FormRow>
      <FormField :label="t('scim.address')"><TextInput :model-value="address" readonly dir="ltr" /></FormField>
      <FormActions v-if="canCopy"><AppButton :aria-label="`${t('tokens.copy')}, ${t('scim.address')}`" @click="copy(address)">{{ t(copied === address ? 'tokens.copied' : 'tokens.copy') }}</AppButton><p role="status" class="sr-only">{{ copied === address ? t('tokens.copied') : '' }}</p></FormActions>
    </FormRow>
    <ul>
      <li v-for="p in list" :key="p.id" class="border-t border-hair py-4">
        <h3 :id="`scim-${p.id}`" tabindex="-1" class="font-bold"><bdi>{{ p.available ? p.name : t('signIn.gone', { name: p.name }) }}</bdi></h3>
        <p>{{ p.tokenCreated ? t('scim.made', { time: formatTime(p.tokenCreated) }) : t('scim.none') }}</p>
        <p v-if="p.oldTokenUntil">{{ t('scim.oldUntil', { time: formatTime(p.oldTokenUntil) }) }}</p>
        <p v-if="p.tokenCreated">{{ p.lastCall ? t('scim.lastCall', { time: formatTime(p.lastCall) }) : t('scim.never') }}</p>
        <p v-if="p.tokenCreated || p.accounts">{{ t('scim.accounts', { count: p.accounts }) }}</p>
        <div v-if="p.problem && p.problemAt" class="mt-2">
          <p class="font-bold">{{ t('scim.problem', { time: formatTime(p.problemAt) }) }}</p>
          <p>{{ t(problems[p.problem]) }}</p>
        </div>
        <div class="mt-2 flex flex-wrap gap-2">
          <AppButton v-if="p.available" :aria-describedby="`scim-${p.id}`" @click="startCreating(p)">{{ t(p.tokenCreated ? 'scim.replace' : 'scim.create') }}</AppButton>
          <AppButton v-if="p.tokenCreated || p.accounts" :aria-describedby="`scim-${p.id}`" @click="startRemoving(p)">{{ removeLabel(p) }}</AppButton>
        </div>
      </li>
    </ul>

    <AppDialog v-model:open="creating" :title="t(token ? 'scim.new' : replacing ? 'scim.replace' : 'scim.create')">
      <p class="mb-3 font-bold wrap-anywhere"><bdi>{{ chosen?.name }}</bdi></p>
      <div v-if="token" ref="result">
        <FormRow>
          <FormField :label="t('scim.new')" :hint="t('scim.tokenHint')"><TextInput :model-value="token" readonly dir="ltr" /></FormField>
          <FormActions v-if="canCopy"><AppButton @click="copy(token)">{{ t(copied === token ? 'tokens.copied' : 'tokens.copy') }}</AppButton><p role="status" class="sr-only">{{ copied === token ? t('tokens.copied') : '' }}</p></FormActions>
        </FormRow>
      </div>
      <form v-else id="scim-token" novalidate @submit.prevent="create">
        <p>{{ t('scim.createText') }}</p>
        <CheckBox v-if="replacing" v-model="keepOld" class="mt-3" :label="t('scim.keepOld')" :hint="t('scim.keepOldHint')" />
      </form>
      <div role="alert"><p v-if="actionFailed" class="mt-3 font-bold text-accent">{{ `${t('error.title')}. ${t('error.text')}` }}</p></div>
      <template #footer>
        <AppButton v-if="token" variant="primary" @click="creating = false">{{ t('action.close') }}</AppButton>
        <template v-else>
          <AppButton @click="creating = false">{{ t('action.cancel') }}</AppButton>
          <AppButton type="submit" form="scim-token" variant="primary">{{ t(replacing ? 'scim.replace' : 'scim.create') }}</AppButton>
        </template>
      </template>
    </AppDialog>

    <AppDialog v-model:open="removing" :title="removeLabel(chosen)">
      <p class="mb-3 font-bold wrap-anywhere"><bdi>{{ chosen?.name }}</bdi></p>
      <template v-if="chosen?.tokenCreated">
        <p>{{ t('scim.removeText') }}</p>
        <CheckBox v-if="chosen.accounts" v-model="release" class="mt-3" :label="t('scim.release')" :hint="t('scim.releaseHint')" />
      </template>
      <template v-else>
        <p>{{ t('scim.accounts', { count: chosen?.accounts ?? 0 }) }}</p>
        <p class="mt-3">{{ t('scim.releaseHint') }}</p>
      </template>
      <div role="alert"><p v-if="actionFailed" class="mt-3 font-bold text-accent">{{ `${t('error.title')}. ${t('error.text')}` }}</p></div>
      <template #footer>
        <AppButton @click="removing = false">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" @click="remove">{{ removeLabel(chosen) }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
