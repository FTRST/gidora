<script setup lang="ts">
import { ref, shallowRef, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { showMore } from '../app/focus'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import type { Sprint } from './sprints'

// The issues of a closed sprint, once someone asks for them.
const { sprint } = defineProps<{ sprint: Sprint }>()
const { t } = useI18n()
const name = useNames()
const open = ref(false)
const issues = shallowRef<Schemas['SoftwareIssueBean'][]>([])
const next = ref<string>()
const status = ref<'new' | 'loading' | 'ready' | 'failed'>('new')
const list = useTemplateRef<HTMLElement>('list')

async function load() {
  if (status.value === 'loading') return
  status.value = 'loading'
  const nextPageToken = next.value
  try {
    const { data } = await api.GET('/rest/software/1.0/sprint/{sprintId}/issue', {
      params: { path: { sprintId: sprint.id } },
      // The contract types fields as empty objects. Send their names.
      querySerializer: () => String(new URLSearchParams({ maxResults: '50', fields: 'summary,status', ...(nextPageToken && { nextPageToken }) })),
    })
    if (!data?.issues) throw new Error()
    issues.value = issues.value.concat(data.issues)
    next.value = data.isLast ? undefined : data.nextPageToken
    status.value = 'ready'
  } catch {
    status.value = 'failed'
  }
}

function toggle() {
  open.value = !open.value
  if (open.value && status.value === 'new') void load()
}
</script>

<template>
  <AppButton :aria-label="`${t(open ? 'sprint.hideIssues' : 'sprint.showIssues')} · ${sprint.name}`" @click="toggle">
    {{ t(open ? 'sprint.hideIssues' : 'sprint.showIssues') }}
  </AppButton>
  <div v-if="open" class="mt-3 grid justify-items-start gap-3">
    <ol v-if="issues.length" ref="list" class="w-full divide-y divide-hair border-y border-hair">
      <li v-for="issue in issues" :key="issue.id">
        <RouterLink :to="`/browse/${issue.key}`" class="group flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 py-2 wrap-anywhere">
          <span class="font-bold text-accent group-hover:underline"><bdi>{{ issue.key }}</bdi></span>
          <bdi class="min-w-0 grow">{{ issue.fields?.summary }}</bdi>
          <span class="rounded bg-tag px-2 text-sm"><span class="sr-only">{{ t('issue.status') }} </span><bdi>{{ name('status', issue.fields?.status?.name) }}</bdi></span>
        </RouterLink>
      </li>
    </ol>
    <LoadingSpinner v-if="status === 'loading'" />
    <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')">
      <AppButton @click="showMore(() => list, load)">{{ t('error.retry') }}</AppButton>
    </EmptyState>
    <EmptyState v-else-if="!issues.length" quiet :title="t('sprint.empty')" />
    <AppButton v-else-if="next" :aria-label="`${t('activity.more')} · ${sprint.name}`" @click="showMore(() => list, load)">{{ t('activity.more') }}</AppButton>
  </div>
</template>
