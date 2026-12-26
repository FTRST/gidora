<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import PageHeader from '../ui/PageHeader.vue'

const { t } = useI18n()
const route = useRoute()
const busy = ref(false)
const done = ref(false)
const problem = ref('')

// Needs a click, because mail scanners open every link.
async function stop() {
  if (busy.value) return
  busy.value = true
  problem.value = ''
  try {
    const { response } = await api.POST('/rest/gidora/1/email-stop/{token}', { params: { path: { token: String(route.params.token) } } })
    done.value = response.ok
    if (!response.ok) problem.value = response.status === 404 ? 'email.stopWrong' : 'issue.saveFailed'
  } catch {
    problem.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
  if (done.value) void nextTick(() => document.getElementById('stopped')?.focus())
}
</script>

<template>
  <PageHeader :title="t('email.stop')" />
  <div class="grid max-w-xl justify-items-start gap-4">
    <p v-if="done" id="stopped" tabindex="-1">{{ t('email.stopped') }}</p>
    <template v-else>
      <p>{{ t('email.stopText') }}</p>
      <AppButton variant="primary" :aria-busy="busy" @click="stop">{{ t('email.stop') }}</AppButton>
    </template>
    <p role="alert" class="font-bold text-accent">{{ problem && t(problem) }}</p>
  </div>
</template>
