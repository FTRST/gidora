<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import TabList from '../ui/TabList.vue'
import TabPanel from '../ui/TabPanel.vue'
import { useTabs } from '../ui/tabs'
import type { Errors } from './useIssue'

const props = defineProps<{ fields: { key: string; tab?: string }[]; errors?: Errors }>()
const { t } = useI18n()
const names = computed(() => [...new Set(props.fields.flatMap(f => f.tab ? [f.tab] : []))])
const membership = computed(() => new Map(props.fields.map(f => [f.key, f.tab || names.value[0]])))
const bad = (tab: string) => props.fields.some(f => membership.value.get(f.key) === tab && props.errors?.[f.key])
const selected = ref('')
const { tabs } = useTabs(() => names.value.map(name => ({ key: name, label: name, error: bad(name) })), selected)
watch(() => props.errors, () => {
  const first = names.value.find(bad)
  if (first) selected.value = first
})
</script>

<template>
  <slot v-if="tabs.length < 2" :includes="(_key: string) => true" />
  <div v-else class="min-w-0">
    <TabList :label="t('issue.details')" class="mb-4" />
    <TabPanel v-for="tab in tabs" :key="tab.key" :tab="tab.key">
      <slot :includes="(key: string) => membership.get(key) === tab.key" />
    </TabPanel>
  </div>
</template>
