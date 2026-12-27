<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import JqlInput from '../search/JqlInput.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'

const props = defineProps<{ boardId: number }>()
const { t } = useI18n()
type Filter = Schemas['BoardQuickFilter']
const filters = shallowRef<Filter[]>([])
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const open = ref(false)
const chosen = shallowRef<Filter>()
const deleting = ref(false)
const name = ref('')
const description = ref('')
const jql = ref('')
const errors = ref<Record<string, string>>({})
const error = ref('')
const dirty = computed(() => !deleting.value && (name.value !== (chosen.value?.name ?? '')
  || description.value !== (chosen.value?.description ?? '') || jql.value !== (chosen.value?.jql ?? '')))
let busy = false

async function load() {
  try {
    const { data, response } = await api.GET('/rest/agile/1.0/board/{boardId}/quickfilter', { params: { path: { boardId: props.boardId } } })
    filters.value = (data?.values ?? []) as Filter[]
    status.value = data ? 'ready' : response.status === 404 ? 'missing' : 'failed'
  } catch {
    status.value = 'failed'
  }
}
onMounted(load)

function edit(filter?: Filter, remove = false) {
  chosen.value = filter
  deleting.value = remove
  name.value = filter?.name ?? ''
  description.value = filter?.description ?? ''
  jql.value = filter?.jql ?? ''
  errors.value = {}
  error.value = ''
  open.value = true
}

async function save(move?: Filter, position?: number) {
  if (busy) return
  busy = true
  errors.value = {}
  error.value = ''
  const filter = move ?? chosen.value
  const boardId = props.boardId
  const params = { path: { boardId, quickFilterId: filter?.id ?? 0 } }
  const body = move ? { position } : { name: name.value, description: description.value, jql: jql.value }
  try {
    const path = '/rest/gidora/1/board/{boardId}/quickfilter/{quickFilterId}'
    const { response, error: problem } = !filter
      ? await api.POST('/rest/gidora/1/board/{boardId}/quickfilter', { params: { path: { boardId } }, body })
      : !move && deleting.value ? await api.DELETE(path, { params }) : await api.PUT(path, { params, body })
    if (!response.ok) {
      const fields = (problem as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
      if (fields.name) errors.value.name = t('boards.nameWrong')
      if (fields.description) errors.value.description = t('quick.descriptionWrong')
      if (fields.jql) errors.value.jql = jql.value.trim() ? fields.jql : t('quick.required')
      if (Object.keys(errors.value).length) void focusError('#quick-form')
      else error.value = fields.board ? 'quick.full' : response.status === 403 ? 'boards.denied' : response.status === 404 ? 'fields.conflict' : 'issue.saveFailed'
      return
    }
    open.value = false
    await load()
    void catchFocus(() => document.getElementById('quick-' + filter?.id) ?? document.getElementById('quick-add'))
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <LoadingSpinner v-if="status === 'loading'" />
  <EmptyState v-else-if="status === 'missing'" :title="t('boards.notFound')" :text="t('boards.notFoundText')" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="load">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <div v-else class="mt-3 border-s-4 border-rule ps-3">
    <EmptyState v-if="!filters.length" :title="t('quick.empty')" />
    <ol v-else>
      <li v-for="(filter, i) in filters" :key="filter.id" class="mb-3">
        <p :id="'quick-' + filter.id" tabindex="-1" class="font-bold"><bdi>{{ filter.name }}</bdi></p>
        <p v-if="filter.description"><bdi>{{ filter.description }}</bdi></p>
        <p class="mb-2 text-muted"><bdi v-if="filter.jql" dir="ltr">{{ filter.jql }}</bdi><template v-else>{{ t('quick.broken') }}</template></p>
        <div class="flex flex-wrap gap-2">
          <AppButton :aria-describedby="'quick-' + filter.id" @click="edit(filter)">{{ t('quick.edit') }}</AppButton>
          <AppButton v-if="i" :aria-describedby="'quick-' + filter.id" @click="save(filter, i - 1)">{{ t('board.up') }}</AppButton>
          <AppButton v-if="i + 1 < filters.length" :aria-describedby="'quick-' + filter.id" @click="save(filter, i + 1)">{{ t('board.down') }}</AppButton>
          <AppButton :aria-describedby="'quick-' + filter.id" @click="edit(filter, true)">{{ t('action.delete') }}</AppButton>
        </div>
      </li>
    </ol>
    <p v-if="!open" role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
    <AppButton v-if="filters.length < 20" id="quick-add" @click="edit()">{{ t('quick.add') }}</AppButton>
    <p v-else>{{ t('quick.full') }}</p>
  </div>
  <AppDialog v-model:open="open" :title="t(deleting ? 'quick.delete' : chosen ? 'quick.edit' : 'quick.add')" :dirty="dirty" wide>
    <form v-if="open" id="quick-form" class="wrap-anywhere" novalidate @submit.prevent="save()">
      <p v-if="deleting"><bdi>{{ chosen?.name }}</bdi></p>
      <template v-else>
        <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="name" dir="auto" /></FormField>
        <FormField :label="t('search.jql') + ' *'" :hint="t('quick.hint')" :error="errors.jql"><JqlInput v-model="jql" /></FormField>
        <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="description" /></FormField>
      </template>
      <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="quick-form" :variant="deleting ? 'danger' : 'primary'">{{ t(deleting ? 'action.delete' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
