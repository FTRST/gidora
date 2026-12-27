<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { pageTitle } from '../app/title'
import NotFoundPage from '../pages/NotFoundPage.vue'
import { trashed } from '../projects/trash'
import TrashNotice from '../projects/TrashNotice.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'
import { choicesIn, failure, fields, hasChoices, inMoves, options, settingsOf, valid, type Choice, type Field } from './fields'

const { t } = useI18n()
const route = useRoute()
const field = ref<Field>()
const choices = ref<Choice[]>([])
const failed = ref(false)
const missing = ref(false)
const open = ref(false)
const chosen = ref<Choice>()
const removing = ref(false)
const inUse = ref(false)
const name = ref('')
const error = ref('')
const trash = ref('')
const flows = ref('')
const failedChoice = ref<Choice>()
const nameError = ref('')
const dirty = computed(() => !removing.value && name.value !== (chosen.value?.value ?? ''))
const title = computed(() => removing.value ? 'action.delete' : chosen.value ? 'fields.rename' : 'fields.addChoice')
/** What the choices are for, if the field has different ones. */
const settings = ref('')
const context = ref('')
const path = computed(() => ({ fieldId: String(route.params.id), contextId: Number(context.value) }))
let latest = 0
let busy = false

async function load() {
  const mine = latest
  const params = path.value
  failed.value = false
  try {
    const [found] = await fields(false, params.fieldId)
    if (mine !== latest) return
    if (!found || found.id !== params.fieldId || !hasChoices(found)) {
      missing.value = true
      return
    }
    const all = await settingsOf(params.fieldId)
    const here = route.query.context ? all.find((s) => s.id === route.query.context) : all[0]
    if (mine !== latest) return
    if (!here) {
      missing.value = true
      return
    }
    const items = await choicesIn(params.fieldId, here.id!)
    if (mine !== latest) return
    context.value = here.id!
    settings.value = all.length > 1 ? here.name : ''
    field.value = found
    choices.value = items
  } catch (e) {
    if (mine !== latest) return
    field.value = undefined
    if (e instanceof Response && [403, 404].includes(e.status)) missing.value = true
    else failed.value = true
  }
}

watch(() => [route.params.id, route.query.context], () => {
  latest++
  field.value = undefined
  open.value = missing.value = busy = false
  error.value = ''
  void load()
}, { immediate: true })
watch(() => missing.value ? t('notFound.title') : field.value ? field.value.name + ' · ' + t('fields.choices') : '', (value) => {
  pageTitle.value = value
})

function start(choice?: Choice, remove = false) {
  if (busy) return
  chosen.value = choice
  removing.value = remove
  failedChoice.value = undefined
  name.value = choice?.value ?? ''
  trash.value = flows.value = error.value = nameError.value = ''
  inUse.value = false
  open.value = true
}

type Action = 'add' | 'rename' | 'toggle' | 'delete' | 'up' | 'down'
function save(action: Action, choice?: Choice) {
  const params = { path: path.value }
  const value = name.value.trim()
  if (!choice) return api.POST(options, { params, body: { options: [{ value }] } })
  const id = choice.id
  if (action === 'delete') {
    return api.DELETE('/rest/api/3/field/{fieldId}/context/{contextId}/option/{optionId}', { params: { path: { ...path.value, optionId: Number(id) } } })
  }
  if (action === 'up' || action === 'down') {
    const index = choices.value.indexOf(choice)
    const after = choices.value[index + (action === 'up' ? -2 : 1)]
    return api.PUT('/rest/api/3/field/{fieldId}/context/{contextId}/option/move', {
      params, body: { customFieldOptionIds: [id], ...(after ? { after: after.id } : { position: 'First' }) },
    })
  }
  const change = action === 'rename' ? { id, value } : { id, disabled: !choice.disabled }
  return api.PUT(options, { params, body: { options: [change] } })
}

async function change(action: Action, choice?: Choice) {
  if (busy) return
  const mine = latest
  busy = true
  error.value = trash.value = flows.value = nameError.value = ''
  failedChoice.value = open.value ? undefined : choice
  try {
    const { response, error: problem } = await save(action, choice)
    if (mine !== latest) return
    if (response.ok) {
      await load()
      if (mine !== latest) return
      open.value = false
      void catchFocus(() => document.getElementById('choice-' + choice?.id) ?? document.querySelector('main h1'))
    } else if (action === 'delete' && (flows.value = inMoves(problem))) {
      error.value = 'actions.choiceInUse'
    } else if (response.status === 400 && action === 'delete') {
      inUse.value = true
    } else if (response.status === 400 && (action === 'add' || action === 'rename')) {
      const limit = action === 'add' && !(problem as Schemas['ErrorCollection'])?.errors?.options
      if (limit) error.value = 'fields.choiceLimit'
      else nameError.value = 'fields.duplicate'
      void focusError('#choice-form')
    } else if (!(trash.value = trashed(problem))) error.value = failure(response.status)
  } catch {
    if (mine === latest) error.value = 'issue.saveFailed'
  } finally {
    if (mine === latest) busy = false
  }
}

function submit() {
  if (removing.value) {
    if (inUse.value && chosen.value?.disabled) return
    return change(inUse.value ? 'toggle' : 'delete', chosen.value)
  }
  if (!valid(name.value)) {
    nameError.value = 'filter.invalid'
    return focusError('#choice-form')
  }
  return change(chosen.value ? 'rename' : 'add', chosen.value)
}
</script>

<template>
  <NotFoundPage v-if="missing" />
  <template v-else>
    <PageHeader :title="t('fields.choices')">
      <RouterLink to="/fields" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('fields.title') }}</RouterLink>
      <RouterLink v-if="field" :to="'/fields/' + field.id + '/settings'" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('fields.settings') }}</RouterLink>
      <AppButton v-if="field" @click="start()">{{ t('fields.addChoice') }}</AppButton>
    </PageHeader>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!field" />
    <section v-else class="max-w-3xl wrap-anywhere">
      <h2 class="mb-3 text-xl tracking-normal normal-case"><bdi>{{ field.name }}</bdi> · <bdi>{{ field.id }}</bdi></h2>
      <p v-if="settings" class="mb-3"><bdi class="font-bold">{{ settings }}</bdi></p>
      <EmptyState v-if="!choices.length" :title="t('fields.noChoices')" />
      <ol v-else class="list-inside list-decimal">
        <li v-for="(choice, i) in choices" :key="choice.id" class="border-t border-hair py-4">
          <bdi :id="'choice-' + choice.id" class="font-bold" tabindex="-1">{{ choice.value }}</bdi>
          <span v-if="choice.disabled"> · {{ t('fields.disabled') }}</span>
          <div class="mt-2 flex flex-wrap gap-2">
            <AppButton :aria-describedby="'choice-' + choice.id" @click="start(choice)">{{ t('fields.rename') }}</AppButton>
            <AppButton v-if="i" :aria-describedby="'choice-' + choice.id" @click="change('up', choice)">{{ t('fields.up') }}</AppButton>
            <AppButton v-if="i + 1 < choices.length" :aria-describedby="'choice-' + choice.id" @click="change('down', choice)">{{ t('fields.down') }}</AppButton>
            <AppButton :aria-describedby="'choice-' + choice.id" @click="change('toggle', choice)">{{ t(choice.disabled ? 'fields.enable' : 'fields.disable') }}</AppButton>
            <AppButton :aria-describedby="'choice-' + choice.id" @click="start(choice, true)">{{ t('action.delete') }}</AppButton>
          </div>
          <p role="alert" class="text-accent">{{ failedChoice === choice && error ? t(error) : '' }}</p>
        </li>
      </ol>
    </section>
  </template>
  <AppDialog v-model:open="open" :title="t(title)" :dirty="dirty">
    <form id="choice-form" class="wrap-anywhere" @submit.prevent="submit">
      <p v-if="removing"><bdi>{{ chosen?.value }}</bdi></p>
      <FormField v-else :label="t('project.name')" :error="nameError && t(nameError)"><TextInput v-model="name" dir="auto" /></FormField>
      <p role="alert" class="text-accent">{{ error ? t(error) : inUse ? t('fields.inUse') : '' }} <bdi>{{ flows }}</bdi></p>
      <TrashNotice :projects="trash" />
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="!inUse || !chosen?.disabled" type="submit" form="choice-form" :variant="removing && !inUse ? 'danger' : 'primary'">{{ t(inUse ? 'fields.disable' : title) }}</AppButton>
    </template>
  </AppDialog>
</template>
