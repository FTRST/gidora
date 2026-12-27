<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppButton from '../ui/AppButton.vue'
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
const show = (activity?: string) => router.replace({ query: { ...route.query, activity } })
const chosen = 'aria-pressed:border-selected-rule aria-pressed:bg-selected aria-pressed:text-selected-ink aria-pressed:underline'
</script>

<template>
  <section :aria-label="t('activity.title')">
    <div class="mb-4 flex flex-wrap items-center gap-x-4 gap-y-2 border-t-4 border-rule pt-4">
      <h2 class="grow text-lg">{{ t('activity.title') }}</h2>
      <div class="flex flex-wrap gap-2">
        <AppButton :class="chosen" :aria-pressed="!history" @click="show()">{{ t('activity.comments') }}</AppButton>
        <AppButton :class="chosen" :aria-pressed="history" @click="show('history')">{{ t('activity.history') }}</AppButton>
      </div>
    </div>
    <!-- Only hidden, so that a comment that is being written stays. -->
    <IssueComments ref="comments" v-show="!history" :issue="issue" :can="can" @changed="emit('changed')" />
    <Worklogs v-if="!history" :key="issue" :issue="issue" :can="can" @changed="emit('changed')" />
    <IssueHistory v-if="history" :issue="issue" :fields="fields" />
  </section>
</template>
