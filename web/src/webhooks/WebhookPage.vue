<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import NotFoundPage from '../pages/NotFoundPage.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SecretDialog from './SecretDialog.vue'
import WebhookDeliveries from './WebhookDeliveries.vue'
import WebhookDialog from './WebhookDialog.vue'
import { arrived, change, eventName, message, one, useTryText, type Webhook } from './webhooks'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { formatTime } = useDates()
const tryText = useTryText()
const id = computed(() => String(route.params.id))
const webhook = ref<Webhook>()
const failed = ref(false)
const missing = ref(false)
const editing = ref(false)
const changingSecret = ref(false)
let latest = 0

async function load() {
  const mine = ++latest
  failed.value = false
  try {
    const { data, response } = await api.GET(one, { params: { path: { id: id.value } } })
    if (mine !== latest) return
    webhook.value = data
    missing.value = response.status === 404
    failed.value = !data && !missing.value
  } catch {
    if (mine !== latest) return
    webhook.value = undefined
    failed.value = true
  }
}
watch(id, () => {
  webhook.value = tested.value = undefined
  missing.value = false
  error.value = ''
  void load()
})
watch(() => (missing.value ? t('notFound.title') : webhook.value ? webhook.value.name + ' · ' + t('webhook.title') : ''), (text) => { pageTitle.value = text })

const tested = ref<Schemas['WebhookTry']>()
const testing = ref(false)
const error = ref('')
const problem = ref('')
let busy = false

/** Runs one request at a time and shows what went wrong. */
async function run(request: () => Promise<{ response: Response; error?: unknown }>) {
  if (busy) return false
  busy = true
  error.value = problem.value = ''
  tested.value = undefined
  try {
    const { response, error: refused } = await request()
    if (response.ok) return true
    problem.value = (refused as Schemas['ErrorCollection'] | undefined)?.errors?.jql ?? ''
    error.value = problem.value ? 'webhook.jqlBroken' : response.status === 404 ? 'fields.conflict' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
  return false
}
async function save(body: Schemas['WebhookChange']) {
  const mine = id.value
  const done = await run(async () => {
    const reply = await change(mine, body)
    if (reply.data && mine === id.value) webhook.value = reply.data
    return reply
  })
  // The button may have gone with what it did.
  if (done) void catchFocus(() => document.querySelector('main h1'))
  return done
}
async function test() {
  if (busy) return
  const mine = id.value
  testing.value = true
  await run(async () => {
    const reply = await api.POST('/rest/gidora/1/webhook/{id}/test', { params: { path: { id: mine } } })
    if (mine === id.value) tested.value = reply.data
    return reply
  })
  testing.value = false
}

type Question = 'delete' | 'turnOff' | 'removeSecret'
const asking = ref(false)
const question = ref<Question>('delete')
function ask(what: Question) {
  if (busy) return
  error.value = problem.value = ''
  question.value = what
  asking.value = true
}
/** Asks first if events would be lost. */
const turnOff = () => (webhook.value?.waiting ? ask('turnOff') : save({ active: false }))
async function confirmed() {
  if (question.value !== 'delete') {
    if (await save(question.value === 'turnOff' ? { active: false } : { secret: '' })) asking.value = false
    return
  }
  const done = await run(async () => {
    const { response } = await api.DELETE(one, { params: { path: { id: id.value } } })
    // 404: someone else deleted it, which is just as good.
    return { response: response.status === 404 ? new Response() : response }
  })
  if (!done) return
  asking.value = false
  await router.push('/people/webhooks')
}
void load()
</script>

<template>
  <NotFoundPage v-if="missing" />
  <template v-else>
    <PageHeader :title="webhook?.name ?? t('webhook.one')" :plain="!!webhook">
      <RouterLink to="/people/webhooks" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('webhook.title') }}</RouterLink>
    </PageHeader>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!webhook" />
    <div v-else class="max-w-3xl wrap-anywhere">
      <div class="mb-4 border-s-4 ps-3" :class="webhook.state === 'on' ? 'border-rule' : 'border-accent'">
        <p class="font-bold">{{ t(message('state', webhook.state)) }}</p>
        <p v-if="webhook.state === 'failing'">{{ t('webhook.help.failing', { date: formatTime(webhook.failingSince ?? webhook.created) }) }}</p>
        <p v-else-if="webhook.state === 'ownerLost'">{{ t('webhook.help.ownerLost', { name: webhook.owner.displayName ?? '' }) }}</p>
        <p v-else-if="webhook.state !== 'on'">{{ t(message('help', webhook.state)) }}</p>
        <p v-if="webhook.state === 'invalidQuery'"><bdi>{{ webhook.queryProblem }}</bdi></p>
        <template v-if="webhook.lastTry">
          <p class="mt-2">{{ t(arrived(webhook.lastTry) ? 'webhook.lastArrived' : 'webhook.lastFailed', { date: formatTime(webhook.lastTry.time) }) }}</p>
          <p v-if="!arrived(webhook.lastTry)">{{ tryText(webhook.lastTry) }}</p>
        </template>
        <p v-else class="mt-2">{{ t('webhook.untried') }}</p>
      </div>
      <div class="flex flex-wrap gap-2">
        <AppButton v-if="webhook.state === 'ownerLost'" @click="save({ takeOver: true })">{{ t('webhook.takeOver') }}</AppButton>
        <AppButton @click="test">{{ t('webhook.test') }}</AppButton>
        <AppButton @click="editing = true">{{ t('webhook.edit') }}</AppButton>
        <!-- One button, so that it keeps the focus. -->
        <AppButton @click="webhook.active ? turnOff() : save({ active: true })">{{ t(webhook.active ? 'webhook.turnOff' : 'webhook.turnOn') }}</AppButton>
        <AppButton variant="danger" @click="ask('delete')">{{ t('action.delete') }}</AppButton>
      </div>
      <p role="status" class="mt-3">
        <template v-if="testing">{{ t('webhook.testing') }}</template>
        <template v-else-if="tested"><b>{{ t(arrived(tested) ? 'webhook.testArrived' : 'webhook.testFailed') }}</b> {{ tryText(tested) }}</template>
      </p>
      <p role="alert" class="font-bold text-accent">{{ !asking && error ? t(error) : '' }} <bdi v-if="!asking">{{ problem }}</bdi></p>

      <dl class="mt-4 grid gap-3">
        <div><dt class="font-bold">{{ t('webhook.url') }}</dt><dd><bdi dir="ltr">{{ webhook.url }}</bdi></dd></div>
        <div>
          <dt class="font-bold">{{ t('webhook.events') }}</dt>
          <dd><ul><li v-for="event in webhook.events" :key="event">{{ t(eventName(event)) }} · <bdi class="text-muted">{{ event }}</bdi></li></ul></dd>
        </div>
        <div><dt class="font-bold">{{ t('search.jql') }}</dt><dd><bdi v-if="webhook.jql" dir="ltr">{{ webhook.jql }}</bdi><template v-else>{{ t('webhook.noJql') }}</template></dd></div>
        <div><dt class="font-bold">{{ t('webhook.owner') }}</dt><dd><bdi>{{ webhook.owner.displayName }}</bdi><p class="text-muted">{{ t('webhook.ownerHint') }}</p></dd></div>
        <div><dt class="font-bold">{{ t('webhook.waiting') }}</dt><dd>{{ webhook.waiting }}</dd></div>
        <div><dt class="font-bold">{{ t('webhook.lost') }}</dt><dd>{{ webhook.lost }}</dd></div>
        <div>
          <dt class="font-bold">{{ t('webhook.secret') }}</dt>
          <dd>
            <p>{{ t(webhook.signed ? 'webhook.signed' : 'webhook.unsigned') }}</p>
            <div class="mt-2 flex flex-wrap gap-2">
              <AppButton @click="changingSecret = true">{{ t(webhook.signed ? 'webhook.replaceSecret' : 'webhook.addSecret') }}</AppButton>
              <AppButton v-if="webhook.signed" @click="ask('removeSecret')">{{ t('webhook.removeSecret') }}</AppButton>
            </div>
          </dd>
        </div>
      </dl>
      <WebhookDeliveries :id="webhook.id" :key="webhook.id" @changed="load" />

      <WebhookDialog v-model:open="editing" :webhook="webhook" @saved="webhook = $event" />
      <SecretDialog v-model:open="changingSecret" :webhook="webhook" @saved="webhook = $event" />
      <AppDialog v-model:open="asking" :title="t(message(question + 'Title'))">
        <p class="mb-3 font-bold wrap-anywhere"><bdi>{{ webhook.name }}</bdi></p>
        <p>{{ question === 'turnOff' ? t('webhook.turnOffText', { count: webhook.waiting }) : t(message(question + 'Text')) }}</p>
        <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
        <template #footer="{ close }">
          <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
          <AppButton variant="danger" @click="confirmed">{{ t(question === 'delete' ? 'action.delete' : message(question)) }}</AppButton>
        </template>
      </AppDialog>
    </div>
  </template>
</template>
