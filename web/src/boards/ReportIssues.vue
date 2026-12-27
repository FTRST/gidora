<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { showMore } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import type { Schemas } from '../api/client'
import type { Work } from './burndown'
import { useEstimates } from './estimates'

// What became of some issues of a closed sprint. `tag` marks those that need a word more.
const { issues, work } = defineProps<{ title: string; issues: Schemas['SprintReportIssue'][]; work: Work; tag: (issue: Schemas['SprintReportIssue']) => string }>()
const { t, n } = useI18n()
const { show } = useEstimates()
const shown = ref(50)
const list = useTemplateRef<HTMLElement>('list')
const sum = computed(() => work.estimate === undefined ? '' : show(work.estimate) + (work.missing ? ` · ${t('estimate.missing', { count: work.missing })}` : ''))
const more = () => showMore(() => list.value, async () => {
  shown.value += 50
  await nextTick()
})
</script>

<template>
  <section class="min-w-0">
    <div class="mb-1 flex flex-wrap items-center gap-2">
      <h2 class="min-w-0 text-lg">{{ title }}</h2>
      <span class="rounded bg-tag px-2">{{ n(work.issues) }}</span>
    </div>
    <p v-if="!issues.length" class="text-muted">{{ t('report.none') }}</p>
    <template v-else>
      <p v-if="sum" class="mb-2 text-muted wrap-anywhere">{{ sum }}</p>
      <ol ref="list" class="divide-y divide-hair border-y border-hair">
        <li v-for="issue in issues.slice(0, shown)" :key="issue.id">
          <RouterLink :to="`/browse/${issue.key}`" class="group flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 py-2 wrap-anywhere">
            <span class="font-bold text-accent group-hover:underline"><bdi>{{ issue.key }}</bdi></span>
            <bdi class="min-w-0 grow">{{ issue.summary }}</bdi>
            <span v-if="issue.estimate !== undefined" class="text-sm text-muted">{{ show(issue.estimate) }}</span>
            <span v-if="tag(issue)" class="rounded bg-tag px-2 text-sm">{{ tag(issue) }}</span>
          </RouterLink>
        </li>
      </ol>
      <AppButton v-if="issues.length > shown" class="mt-3" :aria-label="`${t('activity.more')} · ${title}`" @click="more">{{ t('activity.more') }}</AppButton>
    </template>
  </section>
</template>
