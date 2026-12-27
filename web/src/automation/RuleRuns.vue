<script setup lang="ts">
import { ref, shallowRef, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { showMore } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import ServerText from './ServerText.vue'

// What a rule did lately, newest first. The server leaves out issues that the
// reader can't see. The page must not hint at them, so it shows no count.
const props = defineProps<{ project: string; rule: string }>()
const { t } = useI18n()
const { formatMoment } = useDates()
const list = shallowRef<Schemas['AutomationRun'][]>()
const isLast = ref(true)
const loading = ref(false)
const failed = ref(false)
const rows = useTemplateRef<HTMLElement>('rows')
let latest = 0

/** Reads from the start, or what comes after what is here already. */
async function load(more = false) {
  const attempt = ++latest
  loading.value = true
  failed.value = false
  const known = more ? list.value ?? [] : []
  try {
    const { data } = await api.GET('/rest/gidora/1/project/{projectIdOrKey}/rule/{id}/runs', {
      params: { path: { projectIdOrKey: props.project, id: props.rule }, query: { startAt: known.length } },
    })
    if (attempt !== latest) return
    if (!data) throw new Error()
    // A new one pushes the others down.
    const ids = new Set(known.map((r) => r.id))
    list.value = known.concat(data.values.filter((r) => !ids.has(r.id)))
    isLast.value = data.isLast
  } catch {
    if (attempt !== latest) return
    failed.value = true
    if (!more) list.value = undefined
  }
  loading.value = false
}
void load()
</script>

<template>
  <section class="mt-8">
    <div class="mb-2 flex flex-wrap items-center gap-4">
      <h2 class="min-w-0 grow text-lg">{{ t('automation.runs') }}</h2>
      <AppButton v-if="list" @click="load()">{{ t('webhook.refresh') }}</AppButton>
    </div>
    <p class="mb-4 max-w-prose text-muted">{{ t('automation.runsAbout') }}</p>
    <ol v-if="list?.length" ref="rows">
      <li v-for="r in list" :key="r.id" class="border-t border-hair py-3">
        <p>
          <RouterLink :to="'/browse/' + r.issue.key" class="inline-flex min-h-11 items-center font-bold text-accent underline"><bdi>{{ r.issue.key }}</bdi></RouterLink>
          <span class="text-muted"> · {{ formatMoment(r.time) }}</span>
        </p>
        <p v-if="r.limited" class="font-bold">{{ t('automation.limited') }}</p>
        <p v-if="!r.problem">{{ t(r.queued ? 'automation.queued' : 'automation.worked') }}</p>
        <p v-else-if="r.queued" class="font-bold">{{ t('automation.deliveryFailed', { number: r.action }) }}</p>
        <template v-else>
          <p class="font-bold">{{ r.action ? t('automation.failed', { number: r.action }) : t('automation.runFailed') }}</p>
          <ServerText :text="r.problem" />
        </template>
      </li>
    </ol>
    <LoadingSpinner v-if="loading && !list" />
    <EmptyState v-else-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list ? showMore(() => rows, () => load(true)) : load()">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-else-if="!list?.length" quiet :title="t('automation.noRuns')" />
    <AppButton v-else-if="!isLast" @click="showMore(() => rows, () => load(true))">{{ t('activity.more') }}</AppButton>
  </section>
</template>
