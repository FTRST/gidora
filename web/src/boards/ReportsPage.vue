<script setup lang="ts">
import { computed, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { pageTitle } from '../app/title'
import PageHeader from '../ui/PageHeader.vue'
import type { Count } from './burndown'
import StatusReport from './StatusReport.vue'
import VelocityReport from './VelocityReport.vue'
import { useChoices } from './choices'

const { t } = useI18n()
const route = useRoute()
const project = computed(() => String(route.params.key))
const { days, choice } = useChoices()
const by = choice<Count>('by', ['estimates', 'issues'])
const status = choice('status')
watchEffect(() => (pageTitle.value = `${t('progress.title')} · ${project.value}`))
const link = 'inline-flex min-h-11 items-center font-bold text-accent underline'
</script>

<template>
  <PageHeader :title="t('progress.title')">
    <RouterLink :class="link" :to="{ path: '/board', query: { project } }">{{ t('nav.board') }}</RouterLink>
    <RouterLink :class="link" :to="`/projects/${project}/sprints`">{{ t('sprint.closedTitle') }}</RouterLink>
  </PageHeader>
  <p class="mb-6 max-w-prose">{{ t('report.about') }}</p>
  <div class="grid gap-10">
    <VelocityReport :key="project" v-model:by="by" :project="project" />
    <StatusReport :key="project" v-model:days="days" v-model:status="status" :project="project" />
  </div>
</template>
