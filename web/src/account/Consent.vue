<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import { permissions } from './programs'

const route = useRoute()
const { t } = useI18n()
const details = ref<Schemas['ConsentResult']>()
const problem = ref('')
let request = 0
let busy = false

async function ask(decision?: string) {
  if (decision && busy) return
  const current = ++request
  busy = true
  problem.value = ''
  const revision = details.value?.revision
  if (!decision) details.value = undefined
  const query = route.fullPath.split('#')[0]!.split('?').slice(1).join('?')
  try {
    const { data, response } = await api.POST('/rest/gidora/1/oauth/consent', { body: { query, decision, revision } })
    if (current !== request) return
    if (data?.location) window.location.assign(data.location)
    else if (data?.revision) details.value = data
    else problem.value = response.status === 404 ? 'notFound.title' : response.status === 400 ? 'oauth.invalid' : 'error.title'
  } catch {
    if (current === request) problem.value = 'error.title'
  } finally {
    if (current === request) busy = false
  }
}
watch(() => route.fullPath, () => ask(), { immediate: true })
</script>

<template>
  <PageHeader :title="t('oauth.consent')" />
  <EmptyState v-if="problem" :title="t(problem)"><AppButton @click="ask()">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!details" />
  <section v-else class="max-w-prose space-y-4 wrap-anywhere">
    <h2 class="text-xl"><bdi>{{ details.name }}</bdi></h2>
    <p dir="auto">{{ details.description }}</p>
    <p>{{ t('oauth.request') }}</p>
    <ul class="list-disc ps-6">
      <li v-for="scope in details.scopes" :key="scope">{{ t(permissions[scope]!) }}</li>
    </ul>
    <p>{{ t('oauth.return') }} <bdi dir="ltr">{{ details.redirect }}</bdi></p>
    <div class="flex flex-wrap gap-3">
      <AppButton @click="ask('deny')">{{ t('oauth.deny') }}</AppButton>
      <AppButton variant="primary" @click="ask('allow')">{{ t('oauth.allow') }}</AppButton>
    </div>
  </section>
</template>
