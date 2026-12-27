<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { catchFocus } from '../app/focus'
import type { Option } from '../issues/choices'
import { isolate } from '../permissions/schemes'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import IconButton from '../ui/IconButton.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { validSecret } from '../webhooks/webhooks'
import type { Action } from '../workflows/actions'

const props = defineProps<{ request: boolean; before?: Action; targets: Option[] }>()
const { t } = useI18n()
const initial = props.before?.parameters
const text = ref(initial?.text ?? '')
const url = ref(initial?.url ?? '')
const secret = ref(initial?.secret ?? '')
const chosen = ref(initial?.recipients?.split(',') ?? [])
const picked = ref('')
const errors = ref<Record<string, string>>({})
const root = useTemplateRef<HTMLElement>('root')
const dynamic = ['assignee', 'reporter', 'watchers']
const named = computed(() => chosen.value.filter((key) => !dynamic.includes(key)))
const label = (key: string) => props.targets.find((o) => o.value === key)?.label ?? t('automation.unavailable')
const choices = computed(() => [{ value: '', label: t('automation.chooseTarget') }, ...props.targets.filter((o) => !dynamic.includes(o.value) && !chosen.value.includes(o.value))])
function choose(key: string, add: boolean) {
  if (key) chosen.value = add ? [...chosen.value, key] : chosen.value.filter((k) => k !== key)
  picked.value = ''
  delete errors.value.recipients
  if (!add) void catchFocus(() => root.value?.querySelector('select'))
}

function read(): Action | undefined {
  const wrong: Record<string, string> = {}
  errors.value = wrong
  if (props.request) {
    const address = url.value.trim()
    const parsed = URL.canParse(address) && new URL(address)
    if (!parsed || !/^https?:\/\//.test(address) || parsed.username || parsed.password || address.includes('#') || address.length > 2048) wrong.url = t('webhook.urlWrong')
    if ((secret.value || address !== initial?.url || initial.secret) && !validSecret(secret.value)) wrong.secret = t('webhook.ownSecretWrong')
    if (!Object.keys(wrong).length) return { ruleKey: 'gidora:request', parameters: { url: address, ...(secret.value && { secret: secret.value }) } }
  } else {
    if (!chosen.value.length) wrong.recipients = t('automation.chooseTarget')
    if (!text.value.trim() || [...text.value].length > 1000 || /[{}\0]/.test(text.value.replace(/\{issue\.(key|summary|status|url)\}/g, ''))) wrong.text = t('automation.badMessage')
    if (!Object.keys(wrong).length) return { ruleKey: 'gidora:notify', parameters: { text: text.value, recipients: chosen.value.join(',') } }
  }
}
defineExpose({ read })
</script>

<template>
  <div ref="root" class="min-w-0 wrap-anywhere">
    <template v-if="request">
      <p class="mb-3">{{ t('automation.requestHint') }}</p>
      <FormField :label="t('webhook.url')" :hint="t('webhook.urlHint')" :error="errors.url">
        <TextInput v-model="url" dir="ltr" autocomplete="off" />
      </FormField>
      <FormField :label="t('webhook.ownSecret')" :hint="initial?.url === url && !initial.secret ? t('automation.keepSecret') : t('webhook.ownSecretHint')" :error="errors.secret">
        <TextInput v-model="secret" type="password" dir="auto" autocomplete="new-password" />
      </FormField>
    </template>
    <template v-else>
      <CheckBox v-for="key in dynamic" :key="key" :label="label(key)" :model-value="chosen.includes(key)" @update:model-value="choose(key, $event)" />
      <FormField :label="t('automation.recipients')" :error="errors.recipients">
        <SelectInput v-model="picked" :options="choices" dir="auto" @update:model-value="choose($event, true)" />
      </FormField>
      <ul v-if="named.length" class="mb-3">
        <li v-for="key in named" :key="key" class="flex items-center gap-2">
          <bdi class="min-w-0 grow">{{ label(key) }}</bdi>
          <IconButton icon="close" :label="t('custom.remove', { name: isolate(label(key)) })" @click="choose(key, false)" />
        </li>
      </ul>
      <FormField :label="t('automation.message')" :error="errors.text" :hint="t('automation.messageHint', { fields: isolate('{issue.key} · {issue.summary} · {issue.status} · {issue.url}') })">
        <TextArea v-model="text" />
      </FormField>
    </template>
  </div>
</template>
