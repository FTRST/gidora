<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import NewSecret from './NewSecret.vue'
import SecretChoice, { type SecretKind } from './SecretChoice.vue'
import { change, randomSecret, validSecret, type Webhook } from './webhooks'

// Adds or replaces the secret of a webhook.
const props = defineProps<{ webhook: Webhook }>()
const emit = defineEmits<{ saved: [webhook: Webhook] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const kind = ref<SecretKind>('random')
const own = ref('')
const wrong = ref('')
const failed = ref(false)
const made = ref('')
const replacing = ref(false)
const title = computed(() => t(replacing.value ? 'webhook.replaceSecret' : 'webhook.addSecret'))
let busy = false

watch(open, (now) => {
  // Nobody can read it once this is closed.
  made.value = own.value = wrong.value = ''
  if (!now) return
  kind.value = 'random'
  failed.value = false
  replacing.value = props.webhook.signed
})

async function submit() {
  if (busy) return
  wrong.value = kind.value === 'own' && !validSecret(own.value) ? t('webhook.ownSecretWrong') : ''
  if (wrong.value) return focusError('#secret-form')
  busy = true
  failed.value = false
  const secret = kind.value === 'own' ? own.value : randomSecret()
  try {
    const { data } = await change(props.webhook.id, { secret })
    if (data) {
      emit('saved', data)
      if (kind.value === 'random') made.value = secret
      else open.value = false
    } else failed.value = true
  } catch {
    failed.value = true
  } finally {
    busy = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="title" :dirty="!made && own !== ''">
    <NewSecret v-if="made" :secret="made" />
    <form v-else-if="open" id="secret-form" novalidate @submit.prevent="submit">
      <p v-if="replacing" class="mb-4">{{ t('webhook.replaceText') }}</p>
      <SecretChoice v-model:kind="kind" v-model:own="own" :error="wrong" />
      <p role="alert" class="font-bold text-accent">{{ failed ? t('issue.saveFailed') : '' }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton v-if="made" variant="primary" @click="open = false">{{ t('action.close') }}</AppButton>
      <template v-else>
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="secret-form" variant="primary">{{ t('action.save') }}</AppButton>
      </template>
    </template>
  </AppDialog>
</template>
