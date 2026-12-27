<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import RuleDialog from './RuleDialog.vue'
import { all, maxRules, message, type Rule } from './rules'
import RuleSchedule from './RuleSchedule.vue'
import RuleState from './RuleState.vue'

const { t, n } = useI18n()
const route = useRoute()
const router = useRouter()
const project = computed(() => String(route.params.key))
const rules = ref<Rule[]>()
type Status = 'loading' | 'ready' | 'missing' | 'forbidden' | 'failed'
const status = ref<Status>('loading')
const adding = ref(false)
let latest = 0

async function load() {
  const mine = ++latest
  status.value = 'loading'
  let result: Status = 'failed'
  try {
    const { data, response } = await api.GET(all, { params: { path: { projectIdOrKey: project.value } } })
    if (mine !== latest) return
    rules.value = data
    result = data ? 'ready' : response.status === 404 ? 'missing' : response.status === 403 ? 'forbidden' : 'failed'
  } catch {
    if (mine !== latest) return
  }
  status.value = result
}
watch(project, () => {
  adding.value = false
  void load()
}, { immediate: true })
</script>

<template>
  <PageHeader :title="t('automation.title')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project}`">{{ t('issue.project') }}</RouterLink>
    <AppButton v-if="status === 'ready' && rules!.length < maxRules" @click="adding = true">{{ t('automation.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="status === 'missing'" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <EmptyState v-else-if="status === 'forbidden'" :title="t('automation.forbidden')" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="status === 'loading'" />
  <div v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('automation.about') }}</p>
    <p v-if="rules!.length >= maxRules" class="mb-4 font-bold">{{ t('automation.projectFull', { max: n(maxRules) }, maxRules) }}</p>
    <EmptyState v-if="!rules!.length" :title="t('automation.none')" />
    <ul v-else>
      <li v-for="r in rules" :key="r.id" class="border-t border-hair py-4">
        <RouterLink :to="`/projects/${project}/rules/${r.id}`" class="inline-flex min-h-11 items-center font-bold text-accent underline"><bdi>{{ r.name }}</bdi></RouterLink>
        <p class="mb-2">{{ t(message('event', r.event)) }} · {{ t('automation.actsFor') }} <bdi>{{ r.person.displayName }}</bdi><RuleSchedule :rule="r" /></p>
        <RuleState :rule="r" />
      </li>
    </ul>
  </div>
  <RuleDialog :key="project" v-model:open="adding" :project="project" @saved="router.push(`/projects/${project}/rules/${$event.id}`)" />
</template>
