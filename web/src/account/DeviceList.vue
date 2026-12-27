<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus } from '../app/focus'
import { canAlert, forget, turnOn } from '../notifications/device'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

type Device = Schemas['Device']
const PATH = '/rest/gidora/1/devices'
const { t } = useI18n()
const { formatDay } = useDates()
const session = useSessionStore()
const section = useTemplateRef<HTMLElement>('section')
const devices = ref<Device[]>()
const problem = ref('')
const busy = ref(false)
const possible = canAlert()
const blocked = ref(possible && Notification.permission === 'denied')

async function load() {
  problem.value = ''
  try {
    devices.value = (await api.GET(PATH)).data?.devices
  } catch {
    devices.value = undefined
  }
  if (!devices.value) problem.value = 'error.text'
}
onMounted(load)

const focusTitle = () => catchFocus(() => section.value?.querySelector<HTMLElement>('h2'))

async function add() {
  const account = session.user?.accountId
  if (busy.value || !account) return
  busy.value = true
  problem.value = ''
  const result = await turnOn(account)
  if (result === 'done') {
    await load()
    void focusTitle()
  } else if (result === 'blocked') {
    blocked.value = true
    void focusTitle()
  } else problem.value = `device.${result}`
  busy.value = false
}

async function remove(device: Device) {
  if (busy.value) return
  busy.value = true
  problem.value = ''
  try {
    const { response } = await api.DELETE(`${PATH}/{id}`, { params: { path: { id: device.id } } })
    // 404: it is gone already, which is just as good.
    if (response.ok || response.status === 404) {
      if (device.current) void forget()
      await load()
      void focusTitle()
    } else problem.value = 'error.text'
  } catch {
    problem.value = 'error.text'
  }
  busy.value = false
}
</script>

<template>
  <section ref="section" class="min-w-0 wrap-anywhere">
    <h2 tabindex="-1" class="mb-3 text-lg">{{ t('device.title') }}</h2>
    <p class="mb-3">{{ t('device.about') }}</p>
    <template v-if="devices">
      <p v-if="!devices.length" class="mb-3 text-muted">{{ t('device.none') }}</p>
      <ul v-else class="mb-3 border-t border-hair">
        <li v-for="device in devices" :key="device.id" class="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-hair py-3">
          <div class="min-w-0 grow">
            <p :id="`device-${device.id}`" class="font-bold"><bdi>{{ device.name }}</bdi></p>
            <p class="text-sm text-muted">{{ t('device.added', { date: formatDay(device.created) }) }}<template v-if="device.current"> · {{ t('device.current') }}</template></p>
          </div>
          <AppButton :aria-describedby="`device-${device.id}`" @click="remove(device)">{{ t('device.remove') }}</AppButton>
        </li>
      </ul>
      <template v-if="!devices.some((d) => d.current)">
        <p v-if="!possible">{{ t('device.unsupported') }}</p>
        <p v-else-if="blocked">{{ t('device.blocked') }}</p>
        <AppButton v-else class="max-w-full" :aria-busy="busy" @click="add">{{ t('device.on') }}</AppButton>
      </template>
    </template>
    <AppButton v-else-if="problem" @click="load">{{ t('error.retry') }}</AppButton>
    <LoadingSpinner v-else />
    <div role="alert"><p v-if="problem" class="mt-3 font-bold text-accent">{{ t(problem) }}</p></div>
  </section>
</template>
