<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import { useUnsaved } from '../app/unsaved'
import { isBlank, textLength, type Doc } from '../richtext/doc'
import RichTextEditor from '../richtext/RichTextEditor.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import CommentReaders from './CommentReaders.vue'

// Writes a new comment, or edits one, given as `doc`.
const props = defineProps<{
  issue: string
  doc?: Doc
  /** Who can read the comment that is edited, if it isn't everyone. */
  readers?: Schemas['Visibility']
  /** The name of the button that saves. */
  action: string
  /** Saves the comment, and says whether that worked, or that the readers were refused. */
  save: (doc: Doc, readers?: Schemas['Visibility']) => Promise<boolean | 'readers'>
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const root = useTemplateRef<HTMLElement>('root')
const before = props.doc ?? null
const text = shallowRef<Doc | null>(before)
const readers = shallowRef(props.readers)
const dirty = computed(() => text.value !== before || readers.value !== props.readers)
const error = ref('')
const refused = ref('')
const busy = ref(false)
const asking = ref(false)
useUnsaved(() => dirty.value)
const focus = () => root.value?.querySelector<HTMLElement>('[contenteditable=true]')?.focus()
onMounted(focus)

async function submit() {
  if (busy.value) return
  refused.value = ''
  const doc = text.value
  if (!doc || isBlank(doc)) error.value = t('comment.missing')
  else if (textLength(doc) > 32767) error.value = t('comment.tooLong')
  else if (!dirty.value) emit('close')
  else {
    busy.value = true
    const saved = await props.save(doc, readers.value)
    busy.value = false
    if (saved === 'readers') {
      error.value = ''
      refused.value = t('comment.limitRefused')
      root.value?.querySelector<HTMLElement>('[data-readers] [role=combobox]')?.focus()
      return
    }
    error.value = saved ? '' : t('issue.saveFailed')
    if (saved) emit('close')
  }
  if (error.value) focus()
}
function cancel() {
  if (dirty.value) asking.value = true
  else emit('close')
}
</script>

<template>
  <form ref="root" novalidate @submit.prevent="submit">
    <FormField :label="t('comment.text')" :error="error"><RichTextEditor v-model="text" :place="{ issueKey: issue }" /></FormField>
    <CommentReaders v-model="readers" :issue="issue" :before="props.readers" :error="refused" />
    <div class="flex flex-wrap gap-2 pb-2">
      <AppButton type="submit" variant="primary">{{ action }}</AppButton>
      <AppButton @click="cancel">{{ t('action.cancel') }}</AppButton>
    </div>
    <AppDialog v-model:open="asking" :title="t('dialog.discardQuestion')">
      <p>{{ t('dialog.leaveText') }}</p>
      <template #footer>
        <AppButton @click="asking = false">{{ t('dialog.keepEditing') }}</AppButton>
        <AppButton variant="danger" @click="emit('close')">{{ t('dialog.discard') }}</AppButton>
      </template>
    </AppDialog>
  </form>
</template>
