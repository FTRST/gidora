<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import JqlInput from '../search/JqlInput.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import TextInput from '../ui/TextInput.vue'

type Board = Schemas['ProjectBoard']
// Adds a board to a project, or changes one.
const props = defineProps<{ project: string; board?: Board }>()
const emit = defineEmits<{ saved: [board: Board] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const name = ref('')
const jql = ref('')
const errors = ref<Record<string, string>>({})
const error = ref('')
let busy = false

/** What the person changed. The rest stays as someone else may have changed it. */
const changes = computed(() => {
  const out: Schemas['ProjectBoardChange'] = {}
  if (name.value.trim() !== (props.board?.name ?? '')) out.name = name.value
  if (jql.value.trim() !== (props.board?.jql ?? '')) out.jql = jql.value
  return out
})
const dirty = computed(() => open.value && Object.keys(changes.value).length > 0)

watch(open, (now) => {
  if (!now) return
  name.value = props.board?.name ?? ''
  jql.value = props.board?.jql ?? ''
  errors.value = {}
  error.value = ''
})

async function submit() {
  if (busy) return
  const text = name.value.trim()
  errors.value = !text || [...text].length > 254 ? { name: t('boards.nameWrong') } : {}
  error.value = ''
  if (errors.value.name) return focusError('#board-form')
  if (props.board && !dirty.value) {
    open.value = false
    return
  }
  busy = true
  try {
    const { data, response, error: problem } = props.board
      ? await api.PUT('/rest/gidora/1/board/{boardId}', { params: { path: { boardId: props.board.id } }, body: changes.value })
      : await api.POST('/rest/gidora/1/project/{projectIdOrKey}/boards', { params: { path: { projectIdOrKey: props.project } }, body: { name: name.value, jql: jql.value } })
    if (data) {
      emit('saved', data)
      open.value = false
      return
    }
    const refused = (problem as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    if (refused.name) errors.value.name = t('boards.nameWrong')
    // Only the server knows what is wrong with a query, as on the search page.
    if (refused.jql) errors.value.jql = refused.jql
    if (Object.keys(errors.value).length) void focusError('#board-form')
    else error.value = refused.board ? 'boards.full' : response.status === 403 ? 'boards.denied' : response.status === 404 ? 'fields.conflict' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(board ? 'boards.edit' : 'boards.create')" :dirty="dirty" wide>
    <form v-if="open" id="board-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
      <FormField :label="t('search.jql')" :hint="t('boards.filterHint')" :error="errors.jql"><JqlInput v-model="jql" /></FormField>
      <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="board-form" variant="primary">{{ t('action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
