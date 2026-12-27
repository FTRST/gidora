<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import TextInput from '../ui/TextInput.vue'

// A secret that was just saved. This is the only time that anyone sees it.
const props = defineProps<{ secret: string }>()
const { t } = useI18n()
const copied = ref(false)
const root = useTemplateRef<HTMLElement>('root')
const canCopy = !!navigator.clipboard // only on HTTPS and on this computer

async function copy() {
  try {
    await navigator.clipboard.writeText(props.secret)
    copied.value = true
  } catch {
    // Not allowed. The secret can still be selected.
  }
}
// The button that had focus is gone, so go to the secret, ready to copy.
onMounted(() => {
  const input = root.value?.querySelector('input')
  input?.focus()
  input?.select()
})
</script>

<template>
  <div ref="root">
    <FormRow>
      <FormField :label="t('webhook.newSecret')" :hint="t('webhook.newSecretHint')"><TextInput :model-value="secret" readonly dir="ltr" /></FormField>
      <FormActions v-if="canCopy"><AppButton @click="copy">{{ copied ? t('tokens.copied') : t('tokens.copy') }}</AppButton><p role="status" class="sr-only">{{ copied ? t('tokens.copied') : '' }}</p></FormActions>
    </FormRow>
  </div>
</template>
