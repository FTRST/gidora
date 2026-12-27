<script setup lang="ts">
import { ref, shallowRef, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus, showMore } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { eventName, message, useTryText, type Delivery } from './webhooks'

// The last tries of a webhook, newest first.
const props = defineProps<{ id: string }>()
/** Something was sent or queued, so the rest of the page is out of date. */
const emit = defineEmits<{ changed: [] }>()
const { t, locale } = useI18n()
const { formatMoment } = useDates()
const tryText = useTryText()
const list = shallowRef<Delivery[]>()
const isLast = ref(true)
const loading = ref(false)
const failed = ref(false)
const notice = ref('')
/** The delivery whose button failed, and why. */
const refused = ref({ id: '', text: '' })
const rows = useTemplateRef<HTMLElement>('rows')
const heading = useTemplateRef<HTMLElement>('heading')
let latest = 0
let busy = false

const took = (milliseconds: number) => new Intl.NumberFormat(locale.value, { style: 'unit', unit: 'millisecond' }).format(milliseconds)

/** Reads from the start, or what comes after what is here already. */
async function load(more = false) {
  const mine = ++latest
  loading.value = true
  failed.value = false
  const known = more ? list.value ?? [] : []
  try {
    const { data } = await api.GET('/rest/gidora/1/webhook/{id}/deliveries', { params: { path: { id: props.id }, query: { startAt: known.length } } })
    if (mine !== latest) return
    if (!data) throw new Error()
    // A new one pushes the others down.
    const ids = new Set(known.map((d) => d.id))
    list.value = known.concat(data.values.filter((d) => !ids.has(d.id)))
    isLast.value = data.isLast
  } catch {
    if (mine !== latest) return
    failed.value = true
    if (!more) list.value = undefined
  }
  loading.value = false
}
async function refresh() {
  notice.value = refused.value.id = ''
  emit('changed')
  await load()
}

const reasons = ['waiting', 'off', 'owner', 'jql', 'gone']
async function again(d: Delivery) {
  if (busy) return
  busy = true
  notice.value = ''
  refused.value = { id: '', text: '' }
  try {
    const { response, error } = await api.POST('/rest/gidora/1/webhook/{id}/deliveries/{deliveryId}/send', { params: { path: { id: props.id, deliveryId: d.id } } })
    if (response.ok) {
      notice.value = t('webhook.queued')
      emit('changed')
      await load()
      void catchFocus(() => heading.value)
      return
    }
    const given = (error as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    const reason = reasons.find((key) => key in given)
    refused.value = { id: d.id, text: t(reason ? message('cannot', reason) : response.status === 404 ? 'fields.conflict' : 'webhook.sendFailed') }
  } catch {
    refused.value = { id: d.id, text: t('webhook.sendFailed') }
  } finally {
    busy = false
  }
}
void load()
</script>

<template>
  <section class="mt-8">
    <div class="mb-2 flex flex-wrap items-center gap-4">
      <h2 ref="heading" tabindex="-1" class="min-w-0 grow text-lg">{{ t('webhook.deliveries') }}</h2>
      <AppButton v-if="list" @click="refresh">{{ t('webhook.refresh') }}</AppButton>
    </div>
    <p class="mb-4 max-w-prose text-muted">{{ t('webhook.deliveriesAbout') }}</p>
    <p role="status" class="font-bold">{{ notice }}</p>
    <ol v-if="list?.length" ref="rows">
      <li v-for="d in list" :key="d.id" class="border-t border-hair py-4">
        <p :id="'delivery-' + d.id">
          <b>{{ t(eventName(d.event)) }}</b> ·
          <RouterLink v-if="d.about.type === 'issue' && d.about.name" :to="'/browse/' + d.about.name" class="inline-flex min-h-11 items-center text-accent underline"><bdi>{{ d.about.name }}</bdi></RouterLink>
          <bdi v-else-if="d.about.name">{{ d.about.name }}</bdi>
          <template v-else>{{ t('webhook.unnamed', { id: d.about.id }) }}</template>
        </p>
        <p>{{ tryText(d) }}</p>
        <p class="text-muted">{{ t('webhook.attempt', { count: d.attempt }) }} · {{ formatMoment(d.time) }} · <bdi class="whitespace-nowrap">{{ took(d.milliseconds) }}</bdi></p>
        <p v-if="d.attempt > 1" class="text-muted">{{ t('webhook.happened', { date: formatMoment(d.happened) }) }}</p>
        <p class="text-sm text-muted">{{ t('webhook.identifier') }}: <bdi>{{ d.identifier }}</bdi></p>
        <p v-if="d.waiting">{{ t('webhook.willRetry') }}</p>
        <AppButton v-if="d.again" class="mt-2" :aria-describedby="'delivery-' + d.id" @click="again(d)">{{ t('webhook.again') }}</AppButton>
        <p role="alert" class="font-bold text-accent">{{ refused.id === d.id ? refused.text : '' }}</p>
      </li>
    </ol>
    <LoadingSpinner v-if="loading && !list" />
    <EmptyState v-else-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list ? showMore(() => rows, () => load(true)) : load()">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-else-if="!list?.length" quiet :title="t('webhook.noDeliveries')" />
    <AppButton v-else-if="!isLast" @click="showMore(() => rows, () => load(true))">{{ t('activity.more') }}</AppButton>
  </section>
</template>
