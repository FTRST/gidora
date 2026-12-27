<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import { useReaders } from './readers'

// Chooses who can read a comment or a work entry. Undefined is everyone who can see the issue.
type Visibility = Schemas['Visibility']
const props = defineProps<{ issue: string; before?: Visibility; error?: string; work?: boolean }>()
const model = defineModel<Visibility | undefined>({ required: true })
const { t } = useI18n()
const { choice } = useReaders()
const all = ref<Visibility[]>([])
const failed = ref(false)

const id = (v?: Visibility) => (v ? `${v.type}/${v.identifier ?? ''}` : '')
// Authors can keep a role or group that they have left.
const choices = computed(() => {
  const old = props.before
  if (!old) return all.value
  // The same object, so that choosing it again is no change.
  const same = all.value.map((v) => (id(v) === id(old) ? old : v))
  return same.includes(old) ? same : [old, ...same]
})
const options = computed(() => [{ value: '', label: t('comment.everyone') }, ...choices.value.map((v) => ({ value: id(v), label: choice(v) }))])
const chosen = computed({
  get: () => id(model.value),
  set: (value) => (model.value = choices.value.find((v) => id(v) === value)),
})
const hint = computed(() => (model.value ? t(props.work ? 'work.limitHint' : 'comment.limitHint') : props.before ? t(props.work ? 'work.openHint' : 'comment.openHint') : undefined))

async function load() {
  failed.value = false
  try {
    const { data } = await api.GET('/rest/gidora/1/issue/{issueIdOrKey}/comment-visibility', { params: { path: { issueIdOrKey: props.issue } } })
    if (data) all.value = data
    else failed.value = true
  } catch {
    failed.value = true
  }
}
onMounted(load)
</script>

<template>
  <div data-readers>
    <FormField :label="t(work ? 'work.readers' : 'comment.readers')" :hint="hint" :error="error"><SelectInput v-model="chosen" :options="options" /></FormField>
    <div role="alert">
      <div v-if="failed" class="mb-4 flex flex-wrap items-center gap-4">
        <p class="min-w-0 grow">{{ t('issue.choicesFailed') }}</p>
        <AppButton @click="load">{{ t('error.retry') }}</AppButton>
      </div>
    </div>
  </div>
</template>
