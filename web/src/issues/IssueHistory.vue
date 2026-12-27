<script setup lang="ts">
import { onMounted, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { showMore } from '../app/focus'
import { isolate } from './attachments'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { useNames, type Kind } from './names'
import { usePaged } from './paged'
import { useRuleMark } from './ruleMark'
import type { Fields } from './useIssue'

const props = defineProps<{ issue: string; fields: Fields }>()
const { t } = useI18n()
const { formatDate, formatTime, formatMoment } = useDates()
const name = useNames()
const ruleMark = useRuleMark()

const { items, total, failed, load } = usePaged<Schemas['Changelog']>(async (startAt) => {
  const { data } = await api.GET('/rest/api/3/issue/{issueIdOrKey}/changelog', { params: { path: { issueIdOrKey: props.issue }, query: { startAt, maxResults: 50 } } })
  return data
})
const list = useTemplateRef<HTMLElement>('list')
onMounted(() => load())
// After a change, the next page is what's new. With older ones still to come,
// "Show more" gets there.
// A link to an issue that not everyone here sees leaves the time alone.
watch(() => [props.fields.updated, ...(props.fields.issuelinks ?? []).map((l) => l.id)].join(), () => {
  if (!items.value || items.value.length >= total.value) void load()
})

const labels: Record<string, string> = {
  security: 'issue.security',
  summary: 'issue.summary',
  description: 'issue.description',
  issuetype: 'issue.type',
  status: 'issue.status',
  resolution: 'results.resolution',
  location: 'backlog.location',
  sprint: 'sprint.title',
  priority: 'issue.priority',
  assignee: 'issue.assignee',
  labels: 'issue.labels',
  components: 'issue.components',
  versions: 'issue.versions',
  fixVersions: 'issue.fixVersions',
  duedate: 'issue.dueDate',
  reporter: 'issue.reporter',
  attachment: 'attachment.title',
  Link: 'links.entry',
  parent: 'parent.title',
}
const kinds: Record<string, Kind> = { issuetype: 'type', status: 'status', resolution: 'resolution', priority: 'priority' }
type Item = Schemas['ChangeDetails']
const label = (item: Item) => (labels[item.fieldId ?? ''] ? t(labels[item.fieldId!]!) : item.field)
// Only a field with a date and a time has this in place of an ID.
const exact = /^\d{4}-\d\d-\d\dT[\d:.]+\+0000$/
function value(item: Item, text?: string, id?: string) {
  if (!text) return ''
  if (item.fieldId?.startsWith('customfield_') && id && exact.test(id)) return formatMoment(id)
  // Such as "blocks DEMO-2". The ID is the key of the other issue.
  if (item.fieldId === 'Link' && id && text.endsWith(' ' + id)) return `${name('link', text.slice(0, -id.length - 1))} ${isolate(id)}`
  if (item.fieldId === 'location') return t(text === 'Backlog' ? 'nav.backlog' : 'nav.board')
  if (item.fieldId === 'duedate') return formatDate(text)
  const kind = kinds[item.fieldId ?? '']
  return kind ? name(kind, text) : text
}
/** Before and after. `toString` is also a method, so it can't be read blindly. */
const sides = (item: Item) => [
  { title: t('history.before'), text: value(item, item.fromString, item.from) },
  { title: t('history.after'), text: value(item, Object.hasOwn(item, 'toString') ? item.toString as unknown as string : '', item.to) },
]
</script>

<template>
  <LoadingSpinner v-if="!items && !failed" />
  <ol v-if="items" ref="list" class="mb-4">
    <li class="border-b border-hair pb-3">
      <p class="wrap-anywhere"><bdi class="font-bold">{{ fields.reporter?.displayName }}</bdi><span class="ms-2 text-sm text-muted">{{ fields.created && formatTime(fields.created) }}</span></p>
      <p>{{ t('history.created') }}</p>
    </li>
    <li v-for="entry in items" :key="entry.id" class="border-b border-hair py-3">
      <p class="wrap-anywhere"><bdi class="font-bold">{{ entry.author?.displayName }}</bdi><span class="ms-2 text-sm text-muted">{{ formatTime(entry.created!) }}</span></p>
      <p v-if="entry.historyMetadata" data-by-rule class="text-sm wrap-anywhere">{{ ruleMark(entry.historyMetadata) }}</p>
      <dl class="grid gap-1">
        <div v-for="(item, n) in entry.items" :key="n" class="flex flex-wrap gap-x-3">
          <dt class="min-w-0 wrap-anywhere text-muted"><bdi>{{ label(item) }}</bdi></dt>
          <dd v-if="item.fieldId === 'description'">{{ t('history.descriptionChanged') }}</dd>
          <dd v-else class="flex min-w-0 flex-wrap items-center gap-x-2 wrap-anywhere">
            <template v-for="(side, end) in sides(item)" :key="end">
              <AppIcon v-if="end === 1" name="arrow" class="text-muted" />
              <span class="min-w-0">
                <span class="sr-only">{{ side.title }}: </span>
                <bdi v-if="side.text">{{ side.text }}</bdi>
                <span v-else class="text-muted">{{ item.fieldId === 'assignee' ? t('issue.nobody') : t('issue.none') }}</span>
              </span>
            </template>
          </dd>
        </div>
      </dl>
    </li>
  </ol>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load()">{{ t('error.retry') }}</AppButton></EmptyState>
  <AppButton v-else-if="items && items.length < total" @click="showMore(() => list, load)">{{ t('activity.more') }}</AppButton>
</template>
