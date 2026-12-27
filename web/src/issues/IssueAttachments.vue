<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { isolate, upload, uploadLimit, useFileDrop, useFileSizes } from './attachments'
import { useDates } from '../app/dates'
import { useUnsaved } from '../app/unsaved'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FileButton from '../ui/FileButton.vue'
import IconButton from '../ui/IconButton.vue'

type Attachment = Schemas['Attachment']
const props = defineProps<{ issue: string; files: Attachment[]; can: (key: string) => boolean }>()
/** Files were added or deleted, which updates the issue too. */
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const { formatTime } = useDates()
const session = useSessionStore()
const root = useTemplateRef<HTMLElement>('root')

const { sizeText, tooLarge } = useFileSizes()
const address = (file: Attachment) => `/rest/api/3/attachment/content/${file.id}`
const images = ['image/png', 'image/jpeg', 'image/gif', 'image/webp']
const isImage = (file: Attachment) => images.includes(file.mimeType ?? '')
// Some pictures are too large or broken to have one.
const withoutPreview = ref(new Set<string>())
const thumbnail = (file: Attachment) => {
  if (withoutPreview.value.has(file.id!)) return undefined
  if (file.thumbnail) return `/rest/api/3/attachment/thumbnail/${file.id}?fallbackToDefault=false`
  // The server can't make one of a WebP picture. A small file can stand for itself.
  return isImage(file) && (file.size ?? 0) <= 5 << 20 ? address(file) : undefined
}

const limit = ref(0)
onMounted(async () => {
  limit.value = await uploadLimit() ?? 0
})
const canAdd = computed(() => limit.value > 0 && props.can('CREATE_ATTACHMENTS'))
// The server checks this again.
const canDelete = (file: Attachment) => props.can('DELETE_ALL_ATTACHMENTS')
  || (props.can('DELETE_OWN_ATTACHMENTS') && file.author?.accountId === session.user?.accountId)

const progress = ref('')
const busy = ref(false)
const problems = ref<string[]>([])
useUnsaved(() => busy.value)

const waiting: File[] = []
async function add(files: File[]) {
  waiting.push(...files)
  if (busy.value || !files.length) return
  busy.value = true
  problems.value = []
  let added = false
  for (let file = waiting.shift(); file; file = waiting.shift()) {
    const name = isolate(file.name)
    if (file.size > limit.value) {
      problems.value.push(tooLarge(file, limit.value))
      continue
    }
    progress.value = t('attachment.uploading', { name })
    const { saved, problem } = await upload(props.issue, file)
    progress.value = saved ? t('attachment.added', { name }) : ''
    if (saved) added = true
    else problems.value.push(t(problem, { name }))
  }
  busy.value = false
  if (added) emit('changed')
}

const { over, drag, drop } = useFileDrop(() => canAdd.value, add)

const removing = ref(false)
const chosen = ref<Attachment>()
const removeFailed = ref(false)
const deleting = ref(false)
function startRemoving(file: Attachment) {
  chosen.value = file
  removeFailed.value = false
  removing.value = true
}
async function remove() {
  if (deleting.value || !chosen.value) return
  deleting.value = true
  removeFailed.value = false
  try {
    const { response } = await api.DELETE('/rest/api/3/attachment/{id}', { params: { path: { id: chosen.value.id! } } })
    // 404: it was deleted somewhere else, which is just as good.
    removeFailed.value = !response.ok && response.status !== 404
  } catch {
    removeFailed.value = true
  }
  deleting.value = false
  if (removeFailed.value) return
  removing.value = false
  progress.value = ''
  // The dialog closes in its own tick, and gives the focus back to a button
  // that goes now.
  await nextTick()
  await nextTick()
  emit('changed')
  root.value?.querySelector<HTMLElement>('h2')?.focus()
}
</script>

<template>
  <section v-if="files.length || canAdd" ref="root" class="min-w-0 rounded outline-offset-8" :class="over && 'outline-2 outline-dashed outline-accent'"
    :aria-label="t('attachment.title')" @dragover="drag" @dragleave="over = false" @drop="drop">
    <h2 tabindex="-1" class="flex min-h-11 items-center text-lg">{{ t('attachment.title') }}</h2>
    <ul v-if="files.length" class="mb-3">
      <li v-for="file in files" :key="file.id" class="flex items-center gap-3 border-b border-hair py-2">
        <a v-if="thumbnail(file)" :href="address(file)" target="_blank" rel="noopener" tabindex="-1" aria-hidden="true" class="shrink-0">
          <img :src="thumbnail(file)" alt="" loading="lazy" class="size-12 rounded border border-hair object-cover" @error="withoutPreview.add(file.id!)" />
        </a>
        <div class="min-w-0 grow wrap-anywhere">
          <!-- Only images open in the browser. The server sends the rest as downloads. -->
          <a :id="`attachment-${file.id}`" :href="address(file)" :target="isImage(file) ? '_blank' : undefined" rel="noopener" class="inline-flex min-h-6 items-center font-bold text-accent underline hover:text-accent-hover"><bdi>{{ file.filename }}</bdi></a>
          <p class="text-sm text-muted"><bdi>{{ sizeText(file.size ?? 0) }}</bdi> · <bdi>{{ file.author?.displayName }}</bdi> · <bdi>{{ formatTime(file.created!) }}</bdi></p>
        </div>
        <IconButton v-if="canDelete(file)" icon="trash" :label="t('attachment.delete')" :aria-describedby="`attachment-${file.id}`" @click="startRemoving(file)" />
      </li>
    </ul>
    <template v-if="canAdd">
      <FileButton :aria-busy="busy" @choose="add">{{ t('attachment.add') }}</FileButton>
      <p class="mt-2 text-sm text-muted">{{ t('attachment.hint', { size: isolate(sizeText(limit)) }) }}</p>
    </template>
    <p role="status" class="wrap-anywhere">{{ progress }}</p>
    <div role="alert"><p v-for="(problem, n) in problems" :key="n" class="font-bold wrap-anywhere text-accent">{{ problem }}</p></div>

    <AppDialog v-model:open="removing" :title="t('attachment.deleteTitle')">
      <p class="wrap-anywhere">{{ t('attachment.deleteText', { name: isolate(chosen?.filename) }) }}</p>
      <p v-if="chosen?.thumbnail" class="mt-3">{{ t('attachment.deletePicture') }}</p>
      <div role="alert"><p v-if="removeFailed" class="mt-3 font-bold text-accent">{{ `${t('error.title')}. ${t('error.text')}` }}</p></div>
      <template #footer>
        <AppButton @click="removing = false">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" @click="remove">{{ t('action.delete') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
