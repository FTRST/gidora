<script setup lang="ts">
import { sameText } from '../i18n'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { blocks } from '../issues/links'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'
import { failure } from './fields'

type LinkType = Schemas['IssueLinkTypeInUse']
const { t, n } = useI18n()
const names = useNames()
const items = ref<LinkType[]>()
const failed = ref(false)
const open = ref(false)
const chosen = ref<LinkType>()
const removing = ref(false)
const empty = { name: '', outward: '', inward: '' }
const texts = ref({ ...empty })
const errors = ref<Partial<typeof empty>>({})
const error = ref('')
const title = computed(() => 'linkTypes.' + (removing.value ? 'delete' : chosen.value ? 'edit' : 'add'))
const fields = Object.keys(empty) as (keyof typeof empty)[]
const dirty = computed(() => !removing.value && fields.some((f) => texts.value[f] !== (chosen.value ?? empty)[f]))
const path = '/rest/api/3/issueLinkType/{issueLinkTypeId}'
let busy = false

async function load() {
  failed.value = false
  try {
    items.value = (await api.GET('/rest/gidora/1/issue-link-types')).data
  } catch {
    items.value = undefined
  }
  failed.value = !items.value
}
void load()

function start(item?: LinkType, remove = false) {
  if (busy) return
  chosen.value = item
  removing.value = remove
  const { name, outward, inward } = item ?? empty
  texts.value = { name, outward, inward }
  errors.value = {}
  error.value = ''
  open.value = true
}

function send(body: typeof empty) {
  if (!chosen.value) return api.POST('/rest/api/3/issueLinkType', { body })
  const params = { path: { issueLinkTypeId: chosen.value.id } }
  return removing.value ? api.DELETE(path, { params }) : api.PUT(path, { params, body })
}

async function submit() {
  if (busy) return
  error.value = ''
  errors.value = {}
  const body = { name: texts.value.name.trim(), outward: texts.value.outward.trim(), inward: texts.value.inward.trim() }
  if (!removing.value) {
    for (const f of fields) if (!body[f] || [...body[f]].length > 60) errors.value[f] = t(f === 'name' ? 'resolution.invalid' : 'linkTypes.invalid')
    if (items.value?.some((x) => x.id !== chosen.value?.id && x.name.toLowerCase() === body.name.toLowerCase())) errors.value.name = t('resolution.invalid')
    if (Object.keys(errors.value).length) return focusError('#link-type-form')
  }
  busy = true
  try {
    const { response, error: problem } = await send(body)
    if (response.ok) {
      await load()
      open.value = false
      void catchFocus(() => document.getElementById('link-type-' + chosen.value?.id) ?? document.querySelector('main h1'))
    } else if ((problem as Schemas['ErrorCollection'] | undefined)?.errors?.name) {
      errors.value.name = t('resolution.invalid')
      void focusError('#link-type-form')
    } else error.value = failure(response.status)
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <PageHeader :title="t('linkTypes.title')">
    <AppButton v-if="items" @click="start()">{{ t('linkTypes.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!items" />
  <section v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('linkTypes.explanation') }}</p>
    <ul>
      <li v-for="item in items" :key="item.id" class="border-t border-hair py-4">
        <bdi :id="'link-type-' + item.id" class="font-bold" tabindex="-1">{{ names('linkType', item.name) }}</bdi>
        <p><bdi>{{ names('link', item.outward) }}</bdi><template v-if="!sameText(item.inward, item.outward)"> · <bdi>{{ names('link', item.inward) }}</bdi></template></p>
        <p class="text-sm text-muted">{{ t('linkTypes.count', { count: n(item.links) }) }}</p>
        <p v-if="item.id === blocks" class="text-sm text-muted">{{ t('linkTypes.blocks') }}</p>
        <div class="mt-2 flex flex-wrap gap-2">
          <AppButton :aria-describedby="'link-type-' + item.id" @click="start(item)">{{ t('linkTypes.edit') }}</AppButton>
          <AppButton :aria-describedby="'link-type-' + item.id" @click="start(item, true)">{{ t('action.delete') }}</AppButton>
        </div>
      </li>
    </ul>
  </section>
  <AppDialog v-model:open="open" :title="t(title)" :dirty="dirty">
    <form v-if="open" id="link-type-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <template v-if="removing">
        <p class="font-bold"><bdi>{{ names('linkType', chosen?.name) }}</bdi></p>
        <p>{{ t('linkTypes.deleteText', { count: n(chosen?.links ?? 0) }) }}</p>
        <p v-if="chosen?.id === blocks" class="mt-3">{{ t('linkTypes.deleteBlocks') }}</p>
      </template>
      <template v-else>
        <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="texts.name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('linkTypes.outward') + ' *'" :hint="t('linkTypes.outwardHint')" :error="errors.outward"><TextInput v-model="texts.outward" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('linkTypes.inward') + ' *'" :hint="t('linkTypes.inwardHint')" :error="errors.inward"><TextInput v-model="texts.inward" dir="auto" autocomplete="off" /></FormField>
      </template>
      <p role="alert" class="text-accent">{{ error && t(error) }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="link-type-form" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
