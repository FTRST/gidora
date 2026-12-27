<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'

// Asks before archiving something or bringing it back. `run` returns the message
// for what went wrong. The slot says what will happen.
const props = defineProps<{ title: string; away: boolean; run: () => Promise<string> }>()
const emit = defineEmits<{ done: [] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const error = ref('')
let busy = false
watch(open, () => { error.value = '' })

async function submit() {
  if (busy) return
  busy = true
  error.value = ''
  try {
    error.value = await props.run()
    if (error.value) return
    open.value = false
    emit('done')
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="title">
    <div class="grid gap-3 wrap-anywhere"><slot /></div>
    <template #footer="{ close }">
      <p role="alert" class="grow font-bold text-accent">{{ error && t(error) }}</p>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="primary" @click="submit">{{ t(away ? 'archive.start' : 'archive.restore') }}</AppButton>
    </template>
  </AppDialog>
</template>
