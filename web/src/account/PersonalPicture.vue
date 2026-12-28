<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { typeIcons } from '../issues/typeIcons'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import IconChoice from '../ui/IconChoice.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

// The picture others see beside the person's name: one of the fixed drawings.
// A choice is saved at once; if that fails, the earlier one comes back.
const { t } = useI18n()
const session = useSessionStore()
const shown = ref<number>()
const failed = ref(false)
const saveFailed = ref(false)
const busy = ref(false)
const options = typeIcons.map((x, i) => ({ value: i + 1, label: t(x.label), icon: x.icon }))

async function load() {
  failed.value = false
  const accountId = session.user?.accountId
  if (!accountId) return
  try {
    // The published description leaves people out of the types; the server has them.
    const { data } = await api.GET('/rest/api/3/universal_avatar/type/{type}/owner/{entityId}', {
      params: { path: { type: 'user' as never, entityId: accountId } },
    })
    const id = Number(data?.system?.find((a) => a.isSelected)?.id ?? 1)
    if (data) shown.value = Number.isInteger(id) && id >= 1 && id <= options.length ? id : 1
    else failed.value = true
  } catch {
    failed.value = true
  }
}

const choice = computed({
  get: () => shown.value ?? 1,
  set: (id: number) => void save(id),
})

async function save(id: number) {
  if (busy.value || id === shown.value) return
  const before = shown.value
  shown.value = id
  saveFailed.value = false
  busy.value = true
  try {
    const { response } = await api.PUT('/rest/gidora/1/avatar', { body: { id: String(id) } })
    if (!response.ok) throw new Error()
  } catch {
    shown.value = before
    saveFailed.value = true
  } finally {
    busy.value = false
  }
}
onMounted(load)
</script>

<template>
  <section class="grid min-w-0 gap-3 wrap-anywhere" :aria-busy="busy">
    <h2 class="text-lg">{{ t('account.picture') }}</h2>
    <p>{{ t('account.pictureText') }}</p>
    <IconChoice v-if="shown !== undefined" v-model="choice" :label="t('account.pictureChoice')" :options="options" />
    <AppButton v-else-if="failed" class="max-w-full justify-self-start" @click="load">{{ t('error.retry') }}</AppButton>
    <LoadingSpinner v-else />
    <p role="alert" class="font-bold text-accent">{{ failed ? t('error.text') : saveFailed ? t('account.pictureFailed') : '' }}</p>
  </section>
</template>
