<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import PersonPicker from '../permissions/PersonPicker.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'

// Gives a filter or a dashboard to someone else.
const props = defineProps<{ item?: { id?: string; name?: string }; dashboard?: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ given: [] }>()
const { t } = useI18n()
const person = ref('')
const personError = ref('')
const error = ref('')
const busy = ref(false)
watch(open, () => { person.value = personError.value = error.value = '' })

const texts = computed(() => props.dashboard
  ? { text: 'dashboard.giveText', action: 'dashboard.giveAction', name: 'dashboard.giveName', limit: 'dashboard.giveLimit', missing: 'dashboard.giveMissing' }
  : { text: 'filter.giveText', action: 'filter.giveAction', name: 'filter.giveName', limit: 'filter.giveLimit', missing: 'filter.giveMissing' })
const send = (id: number, newOwner: string) => props.dashboard
  ? api.PUT('/rest/api/3/dashboard/bulk/edit', { body: { action: 'changeOwner', entityIds: [id], changeOwnerDetails: { newOwner, autofixName: false } } })
  : api.PUT('/rest/api/3/filter/{id}/owner', { params: { path: { id } }, body: { accountId: newOwner } })

async function give() {
  if (busy.value) return
  error.value = ''
  personError.value = person.value ? '' : t('groups.choose')
  if (personError.value) return focusError('#give-filter')
  const id = props.item?.id
  // The dialog can show something else by the time the answer comes.
  const here = () => open.value && props.item?.id === id
  busy.value = true
  try {
    const { response, error: problem } = await send(Number(id), person.value)
    if (response.ok) {
      if (here()) open.value = false
      return emit('given')
    }
    if (!here()) return
    const fields = (problem as Schemas['ErrorCollection'] | undefined)?.errors
    const known = fields?.name ? texts.value.name : fields?.filter || fields?.owner ? texts.value.limit : fields?.accountId ? 'filter.giveHidden' : ''
    if (known) {
      personError.value = t(known)
      void focusError('#give-filter')
    } else error.value = t(response.status === 404 ? texts.value.missing : 'issue.saveFailed')
  } catch {
    if (here()) error.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t('filter.give')" :dirty="!!person">
    <form v-if="open" id="give-filter" novalidate class="wrap-anywhere" @submit.prevent="give">
      <p class="mb-3"><bdi class="font-bold">{{ item?.name }}</bdi></p>
      <p class="mb-4">{{ t(texts.text) }}</p>
      <PersonPicker v-model="person" :error="personError" />
      <p role="alert" class="text-accent">{{ error }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="give-filter" variant="primary">{{ t(texts.action) }}</AppButton>
    </template>
  </AppDialog>
</template>
