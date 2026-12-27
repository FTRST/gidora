<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import SecurityTag from '../issues/SecurityTag.vue'
import { catalogue, isFixed, resolve } from '../search/columns'
import ColumnValue from '../search/ColumnValue.vue'
import { search, type Content } from './content'
import FilterLink from './FilterLink.vue'

const props = defineProps<{ content: Extract<Content, { kind: 'issues' }> }>()
const { t } = useI18n()
// A field can be gone since it was chosen.
const columns = computed(() => resolve(props.content.columns, catalogue(props.content.fields, t)).filter((c) => !isFixed(c.id)))
const tagged = computed(() => !columns.value.some((c) => c.id === 'security'))
</script>

<template>
  <p v-if="!content.issues.length">{{ t('search.none') }}</p>
  <template v-else>
    <p class="text-sm text-muted">{{ t('search.shown', { shown: content.issues.length, total: content.total }) }}</p>
    <ul>
      <li v-for="i in content.issues" :key="i.id" class="border-b border-hair py-2">
        <RouterLink :to="`/browse/${i.key}`" class="flex min-h-11 items-center text-accent underline">
          <span class="min-w-0"><bdi class="font-bold">{{ i.key }}</bdi> · <bdi>{{ i.fields?.summary }}</bdi></span>
        </RouterLink>
        <SecurityTag v-if="tagged" :name="i.fields?.security?.name" />
        <dl v-if="columns.length" class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,7rem),1fr))] gap-x-4 gap-y-1">
          <div v-for="c in columns" :key="c.id" class="min-w-0">
            <dt class="text-sm text-muted"><bdi>{{ c.label }}</bdi></dt>
            <dd><ColumnValue :column="c" :issue="i" /></dd>
          </div>
        </dl>
      </li>
    </ul>
  </template>
  <FilterLink :filter="content.filter" :to="search(content.jql)" />
</template>
