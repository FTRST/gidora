<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import type { ActionNames } from '../workflows/actions'
import ActionList from './ActionList.vue'
import RuleDialog from './RuleDialog.vue'
import RuleRuns from './RuleRuns.vue'
import { message, one, useRuleNames, useRuleState, type Change, type Rule } from './rules'
import RuleSchedule from './RuleSchedule.vue'
import RuleState from './RuleState.vue'
import RuleTrial from './RuleTrial.vue'
import ServerText from './ServerText.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const readNames = useRuleNames()
const { mine } = useRuleState()
const project = computed(() => String(route.params.key))
const id = computed(() => String(route.params.id))
const path = () => ({ projectIdOrKey: project.value, id: id.value })
const list = computed(() => `/projects/${project.value}/rules`)

const rule = ref<Rule>()
const restricted = computed(() => rule.value?.actions.some((a) => a.ruleKey === 'gidora:request' && !a.parameters.url))
const names = ref<ActionNames>()
type Status = 'loading' | 'ready' | 'missing' | 'forbidden' | 'failed'
const status = ref<Status>('loading')
const editing = ref(false)
const notice = ref('')
const error = ref('')
/** What the server says is wrong, in English. */
const refused = ref('')
const asking = ref(false)
const question = ref<'delete' | 'takeOver'>('delete')
let latest = 0
let busy = false

async function load() {
  const attempt = ++latest
  status.value = 'loading'
  notice.value = error.value = refused.value = ''
  let result: Status = 'failed'
  try {
    const { data, response } = await api.GET(one, { params: { path: path() } })
    const found = data && await readNames(project.value, data.actions)
    if (attempt !== latest) return
    rule.value = data
    names.value = found
    result = data ? 'ready' : response.status === 404 ? 'missing' : response.status === 403 ? 'forbidden' : 'failed'
  } catch {
    if (attempt !== latest) return
  }
  status.value = result
}
watch([project, id], () => {
  editing.value = asking.value = false
  void load()
}, { immediate: true })
watch([status, () => rule.value?.name], () => {
  pageTitle.value = status.value === 'ready' ? `${rule.value!.name} · ${t('automation.title')}` : ''
}, { immediate: true })

function saved(now: Rule, found?: ActionNames) {
  rule.value = now
  if (found) names.value = found
  notice.value = now.takenOver ? 'automation.tookOver' : ''
  error.value = refused.value = ''
}

/** Runs one request at a time. Says whether it worked, and otherwise what is wrong. */
async function run(request: () => Promise<{ response: Response; error?: unknown }>) {
  if (busy) return false
  busy = true
  notice.value = error.value = refused.value = ''
  const attempt = latest
  try {
    const { response, error: reason } = await request()
    if (attempt !== latest) return false
    if (response.ok) return true
    const wrong = (reason as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    refused.value = Object.values(wrong).join(' ')
    error.value = refused.value ? 'automation.refused' : response.status === 409 ? 'automation.changed' : [403, 404].includes(response.status) ? 'fields.conflict' : 'issue.saveFailed'
  } catch {
    if (attempt === latest) error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
  return false
}
async function save(change: Change) {
  const attempt = latest
  const done = await run(async () => {
    const reply = await api.PUT(one, { params: { path: path() }, body: { version: rule.value!.version, ...change } })
    if (reply.data && attempt === latest) saved(reply.data)
    return reply
  })
  if (done) {
    asking.value = false
    // The button may have gone with what it did.
    void catchFocus(() => document.querySelector('main h1'))
  }
}
async function remove() {
  const back = list.value
  const done = await run(async () => {
    const { response } = await api.DELETE(one, { params: { path: path() } })
    // 404: someone else deleted it, which is just as good.
    return { response: response.status === 404 ? new Response() : response }
  })
  if (!done) return
  asking.value = false
  await router.push(back)
}
function ask(what: typeof question.value) {
  if (busy) return
  notice.value = error.value = refused.value = ''
  question.value = what
  asking.value = true
}
function toggle() {
  if (rule.value!.active) return save({ active: false })
  return mine(rule.value!) ? save({ active: true }) : ask('takeOver')
}
</script>

<template>
  <PageHeader :title="status === 'ready' ? rule!.name : t('automation.one')" :plain="status === 'ready'">
    <RouterLink :to="list" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('automation.title') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="status === 'missing'" :title="t('automation.notFound')" :text="t('automation.notFoundText')" />
  <EmptyState v-else-if="status === 'forbidden'" :title="t('automation.forbidden')" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="status === 'loading'" />
  <div v-else-if="rule && names" class="max-w-3xl wrap-anywhere">
    <RuleState :rule="rule" />
    <p v-if="restricted" class="mt-3">{{ t('automation.adminOnly') }}</p>
    <p v-if="rule.jqlHidden" class="mt-3">{{ t('automation.hidden') }}</p>
    <div class="mt-4 flex flex-wrap gap-2">
      <!-- One button, so that it keeps the focus. Nobody can take over what they can't read. -->
      <AppButton v-if="rule.active || (!rule.jqlHidden && !restricted)" @click="toggle">{{ t(rule.active ? 'webhook.turnOff' : 'webhook.turnOn') }}</AppButton>
      <AppButton v-if="!restricted && rule.active && !mine(rule) && !rule.jqlHidden" @click="ask('takeOver')">{{ t('webhook.takeOver') }}</AppButton>
      <AppButton v-if="!restricted" @click="editing = true">{{ t('automation.edit') }}</AppButton>
      <AppButton variant="danger" @click="ask('delete')">{{ t('action.delete') }}</AppButton>
    </div>
    <p role="status" class="mt-3 font-bold">{{ notice && t(notice) }}</p>
    <div role="alert">
      <template v-if="!asking && error">
        <p class="font-bold text-accent">{{ t(error) }}</p>
        <ServerText :text="refused" />
        <AppButton v-if="error === 'automation.changed'" class="mt-2" @click="load">{{ t('workflow.reload') }}</AppButton>
      </template>
    </div>

    <dl class="mt-4 grid gap-3">
      <div><dt class="font-bold">{{ t('automation.when') }}</dt><dd>{{ t(message('event', rule.event)) }} <RuleSchedule :rule="rule" /></dd></div>
      <div v-if="!rule.jqlHidden"><dt class="font-bold">{{ t('automation.condition') }}</dt><dd><bdi v-if="rule.jql" dir="ltr">{{ rule.jql }}</bdi><template v-else>{{ t('automation.everyIssue') }}</template></dd></div>
      <div><dt class="font-bold">{{ t('automation.actions') }}</dt><dd><ActionList :actions="rule.actions" :names="names" /></dd></div>
      <div><dt class="font-bold">{{ t('automation.actsFor') }}</dt><dd><bdi>{{ rule.person.displayName }}</bdi><p class="text-muted">{{ t('automation.actsForHint') }}</p></dd></div>
    </dl>
    <!-- A trial of a hidden condition would tell what it names. -->
    <RuleTrial v-if="!restricted && !rule.jqlHidden" :key="`${rule.id} ${rule.version}`" :project="project" :rule="rule" />
    <RuleRuns :key="rule.id" :project="project" :rule="rule.id" />

    <RuleDialog v-model:open="editing" :project="project" :rule="rule" @saved="saved" />
    <AppDialog v-model:open="asking" :title="t(question === 'delete' ? 'automation.deleteTitle' : 'automation.takeOverTitle')">
      <p class="mb-3 font-bold wrap-anywhere"><bdi>{{ rule.name }}</bdi></p>
      <p v-if="question === 'delete'">{{ t('automation.deleteText') }}</p>
      <template v-else>
        <p>{{ t('automation.takeOverText', { name: isolate(rule.person.displayName) }) }}</p>
        <p v-if="!rule.active" class="mt-2">{{ t('automation.takeOverOn') }}</p>
      </template>
      <div role="alert">
        <p v-if="error" class="mt-2 font-bold text-accent">{{ t(error) }}</p>
        <ServerText :text="refused" />
      </div>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton v-if="question === 'delete'" variant="danger" @click="remove">{{ t('action.delete') }}</AppButton>
        <AppButton v-else-if="error === 'automation.changed'" @click="asking = false; load()">{{ t('workflow.reload') }}</AppButton>
        <AppButton v-else variant="primary" @click="save({ active: true })">{{ t('webhook.takeOver') }}</AppButton>
      </template>
    </AppDialog>
  </div>
</template>
