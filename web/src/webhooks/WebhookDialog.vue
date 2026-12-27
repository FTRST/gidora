<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import JqlInput from '../search/JqlInput.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import TextInput from '../ui/TextInput.vue'
import NewSecret from './NewSecret.vue'
import SecretChoice, { type SecretKind } from './SecretChoice.vue'
import { change, eventGroups, eventName, path, randomSecret, validSecret, type Webhook, type WebhookEvent } from './webhooks'

// Adds a webhook, or changes one. Its secret has a dialog of its own afterwards.
const props = defineProps<{ webhook?: Webhook }>()
/** `saved` comes when it is saved, `finished` when nothing is left to show. */
const emit = defineEmits<{ saved: [webhook: Webhook]; finished: [webhook: Webhook] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()

interface Form { name: string; url: string; events: WebhookEvent[]; jql: string }
const start = (): Form => ({ name: props.webhook?.name ?? '', url: props.webhook?.url ?? '', events: [...props.webhook?.events ?? []], jql: props.webhook?.jql ?? '' })
const form = ref(start())
let before = form.value
const kind = ref<SecretKind>('random')
const own = ref('')
const errors = ref<Record<string, string>>({})
const error = ref('')
/** A new webhook, once it is saved, and its secret if that has to be shown. */
const created = ref<Webhook>()
const made = ref('')
let busy = false

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b)
const ordered = (events: WebhookEvent[]) => eventGroups.flatMap((g) => g.events).filter((e) => events.includes(e))
/** What the person changed. The rest stays as someone else may have changed it. */
const changes = computed(() => {
  const out: Schemas['WebhookChange'] = {}
  if (form.value.name.trim() !== before.name) out.name = form.value.name
  if (form.value.url.trim() !== before.url) out.url = form.value.url
  if (form.value.jql.trim() !== before.jql) out.jql = form.value.jql
  if (!same(ordered(form.value.events), ordered(before.events))) out.events = ordered(form.value.events)
  return out
})
const dirty = computed(() => open.value && !made.value && (Object.keys(changes.value).length > 0 || own.value !== ''))

watch(open, (now) => {
  if (!now) {
    // Also when the X closed it: the webhook is there.
    if (created.value) emit('finished', created.value)
    created.value = undefined
    made.value = own.value = ''
    return
  }
  before = start()
  form.value = start()
  kind.value = 'random'
  errors.value = {}
  error.value = ''
})

function toggle(event: WebhookEvent, on: boolean) {
  form.value.events = on ? [...form.value.events, event] : form.value.events.filter((e) => e !== event)
  delete errors.value.events
}

function wrong() {
  const found: Record<string, string> = {}
  const { name, url, events } = form.value
  if (!name.trim() || [...name.trim()].length > 100) found.name = t('tokens.nameError')
  if (!/^https?:\/\/[^/]/i.test(url.trim())) found.url = t('webhook.urlWrong')
  if (!events.length) found.events = t('webhook.eventsWrong')
  if (!props.webhook && kind.value === 'own' && !validSecret(own.value)) found.secret = t('webhook.ownSecretWrong')
  return found
}
async function focusWrong() {
  await nextTick()
  document.querySelector<HTMLElement>('#webhook-form :is([aria-invalid=true], [data-wrong] input)')?.focus()
}

async function submit() {
  if (busy) return
  errors.value = wrong()
  error.value = ''
  if (Object.keys(errors.value).length) return focusWrong()
  if (props.webhook && !Object.keys(changes.value).length) {
    open.value = false
    return
  }
  busy = true
  const secret = kind.value === 'random' ? randomSecret() : kind.value === 'own' ? own.value : undefined
  try {
    const { data, response, error: problem } = props.webhook
      ? await change(props.webhook.id, changes.value)
      : await api.POST(path, { body: { ...form.value, events: ordered(form.value.events), secret } })
    if (data) {
      emit('saved', data)
      if (!props.webhook) created.value = data
      if (!props.webhook && kind.value === 'random') made.value = secret!
      else open.value = false
      return
    }
    const refused = (problem as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    if (refused.name) errors.value.name = t('tokens.nameError')
    if (refused.url) errors.value.url = t('webhook.urlWrong')
    if (refused.events) errors.value.events = t('webhook.eventsWrong')
    if (refused.secret) errors.value.secret = t('webhook.ownSecretWrong')
    // Only the server knows what is wrong with a query, as on the search page.
    if (refused.jql) errors.value.jql = refused.jql
    if (Object.keys(errors.value).length) void focusWrong()
    else error.value = response.status === 409 ? 'webhook.full' : response.status === 404 ? 'fields.conflict' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(made ? 'webhook.added' : webhook ? 'webhook.edit' : 'webhook.add')" :dirty="dirty" wide>
    <NewSecret v-if="made" :secret="made" />
    <form v-else-if="open" id="webhook-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <p v-if="!webhook" class="mb-4 border-s-4 border-accent ps-3">{{ t('webhook.sends') }}</p>
      <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="form.name" dir="auto" autocomplete="off" /></FormField>
      <FormField :label="t('webhook.url') + ' *'" :hint="t('webhook.urlHint')" :error="errors.url">
        <TextInput v-model="form.url" dir="ltr" inputmode="url" autocomplete="off" autocapitalize="off" spellcheck="false" />
      </FormField>
      <fieldset class="mb-4 min-w-0" :data-wrong="!!errors.events || undefined" :aria-describedby="errors.events && 'events-error'">
        <legend class="font-bold">{{ t('webhook.events') + ' *' }}</legend>
        <div class="grid gap-x-6 sm:grid-cols-2">
          <div v-for="group in eventGroups" :key="group.title" role="group" :aria-label="t(group.title)" class="min-w-0">
            <p class="mt-2 text-muted" aria-hidden="true">{{ t(group.title) }}</p>
            <CheckBox v-for="event in group.events" :key="event" :label="t(eventName(event))" :hint="event"
              :model-value="form.events.includes(event)" @update:model-value="toggle(event, $event)" />
          </div>
        </div>
        <p id="events-error" role="alert" class="text-sm font-bold text-accent">{{ errors.events }}</p>
      </fieldset>
      <FormField :label="t('search.jql')" :hint="t('webhook.jqlHint')" :error="errors.jql"><JqlInput v-model="form.jql" /></FormField>
      <SecretChoice v-if="!webhook" v-model:kind="kind" v-model:own="own" optional :error="errors.secret" />
      <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton v-if="made" variant="primary" @click="open = false">{{ t('action.close') }}</AppButton>
      <template v-else>
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="webhook-form" variant="primary">{{ t('action.save') }}</AppButton>
      </template>
    </template>
  </AppDialog>
</template>
