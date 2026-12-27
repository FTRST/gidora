<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { pageTitle } from '../app/title'
import PageHeader from '../ui/PageHeader.vue'
import FilterReport from './FilterReport.vue'
import { useChoices } from './choices'
import type { Per } from './progress'

const { t } = useI18n()
const route = useRoute()
const filter = computed(() => Number(route.params.id))
const { days, choice } = useChoices()
const per = choice<Per>('per', ['week', 'day'])
const link = 'inline-flex min-h-11 items-center font-bold text-accent underline'
</script>

<template>
  <PageHeader :title="t('progress.createdAndFinished')">
    <RouterLink :class="link" :to="{ path: '/search', query: { filter } }">{{ t('nav.search') }}</RouterLink>
    <RouterLink :class="link" to="/filters">{{ t('filter.title') }}</RouterLink>
  </PageHeader>
  <div class="mb-6 grid max-w-prose gap-2">
    <p>{{ t('report.about') }}</p>
    <p>{{ t('progress.createdAbout') }}</p>
  </div>
  <FilterReport :key="filter" v-model:days="days" v-model:per="per" :filter="filter" @named="pageTitle = $event && `${$event} · ${t('progress.createdAndFinished')}`" />
</template>
