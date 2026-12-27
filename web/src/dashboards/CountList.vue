<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useNames, type Kind } from '../issues/names'
import { narrowed, search, type Content } from './content'
import { countable, several } from './fields'
import FilterLink from './FilterLink.vue'

const props = defineProps<{ content: Extract<Content, { kind: 'counts' }> }>()
const { t, n } = useI18n()
const translate = useNames()
const kinds: Record<string, Kind> = { status: 'status', priority: 'priority', type: 'type', resolution: 'resolution' }
const counts = computed(() => props.content.counts)
const label = computed(() => countable(props.content.fields, t).find((f) => f.value === props.content.field)?.label)

interface Row { name: string; count: number; project?: string; to?: object; muted?: boolean }
const rows = computed(() => {
  const { values, empty, others, jql } = counts.value
  const kind = kinds[props.content.field]
  // Two projects can have a component or a version with the same name.
  const mixed = new Set(values.map((v) => v.project)).size > 1
  const out: Row[] = values.map((v) => ({
    name: kind ? translate(kind, v.name) : v.name, count: v.count, project: mixed ? v.project : undefined, to: search(narrowed(jql, v.jql)),
  }))
  if (others) out.push({ name: t('dashboard.others', { count: n(others.values) }), count: others.count, muted: true })
  if (empty) out.push({ name: t(props.content.field === 'assignee' ? 'issue.nobody' : 'issue.none'), count: empty.count, to: search(narrowed(jql, empty.jql)), muted: true })
  return out
})
</script>

<template>
  <p v-if="!counts.total">{{ t('search.none') }}</p>
  <template v-else>
    <p class="text-sm text-muted"><bdi>{{ label }}</bdi> · {{ t('component.issues', { count: n(counts.total) }) }}</p>
    <ul>
      <li v-for="(row, index) in rows" :key="index" class="border-b border-hair pb-2">
        <div class="flex min-h-11 items-center gap-4">
          <component :is="row.to ? 'RouterLink' : 'span'" :to="row.to" class="flex min-h-11 min-w-0 grow items-center" :class="row.to ? 'text-accent underline' : 'text-muted'">
            <span class="min-w-0"><bdi>{{ row.name }}</bdi><template v-if="row.project"> · <bdi>{{ row.project }}</bdi></template></span>
          </component>
          <span class="font-bold tabular-nums">{{ n(row.count) }}</span>
        </div>
        <div aria-hidden="true" class="h-3 rounded-sm border border-rule">
          <div class="h-full" :class="row.muted ? 'bg-muted' : 'bg-ink'" :style="{ width: `${(100 * row.count) / counts.total}%` }" />
        </div>
      </li>
    </ul>
    <p v-if="several(content.field)" class="mt-2 text-sm text-muted">{{ t('dashboard.several') }}</p>
  </template>
  <FilterLink :filter="content.filter" :to="search(counts.jql)" />
</template>
