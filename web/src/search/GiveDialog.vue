<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import PersonPicker from '../permissions/PersonPicker.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'

const props = defineProps<{ filter?: Schemas['FilterDetails'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ given: [] }>()
const { t } = useI18n()
const person = ref('')
const personError = ref('')
const error = ref('')
const busy = ref(false)
watch(open, () => { person.value = personError.value = error.value = '' })

async function give() {
  if (busy.value) return
  error.value = ''
  personError.value = person.value ? '' : t('groups.choose')
  if (personError.value) return focusError('#give-filter')
  const id = props.filter?.id
  // The dialog can show another filter by the time the answer comes.
  const here = () => open.value && props.filter?.id === id
  busy.value = true
  try {
    const { response, error: problem } = await api.PUT('/rest/api/3/filter/{id}/owner', { params: { path: { id: Number(id) } }, body: { accountId: person.value } })
    if (response.ok) {
      if (here()) open.value = false
      return emit('given')
    }
    if (!here()) return
    const fields = (problem as Schemas['ErrorCollection'] | undefined)?.errors
    const known = fields?.name ? 'filter.giveName' : fields?.filter ? 'filter.giveLimit' : fields?.accountId ? 'filter.giveHidden' : ''
    if (known) {
      personError.value = t(known)
      void focusError('#give-filter')
    } else error.value = t(response.status === 404 ? 'filter.giveMissing' : 'issue.saveFailed')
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
      <p class="mb-3"><bdi class="font-bold">{{ filter?.name }}</bdi></p>
      <p class="mb-4">{{ t('filter.giveText') }}</p>
      <PersonPicker v-model="person" :error="personError" />
      <p role="alert" class="text-accent">{{ error }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="give-filter" variant="primary">{{ t('filter.giveAction') }}</AppButton>
    </template>
  </AppDialog>
</template>
