<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import TabList from '../ui/TabList.vue'
import TabPanel from '../ui/TabPanel.vue'
import { useTabs } from '../ui/tabs'
import IssueComments from './IssueComments.vue'
import Worklogs from './Worklogs.vue'
import IssueHistory from './IssueHistory.vue'
import type { Fields } from './useIssue'

// What people said and did about an issue. The chosen view is in the address.
defineProps<{ issue: string; fields: Fields; can: (key: string) => boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const comments = useTemplateRef('comments')
defineExpose({ reload: () => comments.value?.reload() })
const route = useRoute()
const router = useRouter()

const history = computed(() => route.query.activity === 'history')
const view = computed({
  get: () => (history.value ? 'history' : 'comments'),
  set: (key) => void router.replace({ query: { ...route.query, activity: key === 'history' ? key : undefined } }),
})
useTabs(() => [{ key: 'comments', label: t('activity.comments') }, { key: 'history', label: t('activity.history') }], view)
</script>

<template>
  <section :aria-label="t('activity.title')">
    <h2 class="border-t-4 border-rule py-4 text-lg">{{ t('activity.title') }}</h2>
    <TabList :label="t('activity.title')" class="mb-4" />
    <!-- Only hidden, so that a comment that is being written stays. -->
    <TabPanel tab="comments">
      <IssueComments ref="comments" :issue="issue" :can="can" @changed="emit('changed')" />
      <Worklogs v-if="!history" :key="issue" :issue="issue" :can="can" @changed="emit('changed')" />
    </TabPanel>
    <TabPanel tab="history"><IssueHistory v-if="history" :issue="issue" :fields="fields" /></TabPanel>
  </section>
</template>
