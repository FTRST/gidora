<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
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
const { t, locale } = useI18n()
const { formatTime } = useDates()
const session = useSessionStore()
const root = useTemplateRef<HTMLElement>('root')

const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte']
function sizeText(bytes: number) {
  const power = bytes < 1024 ? 0 : Math.min(3, Math.floor(Math.log2(bytes) / 10))
  return new Intl.NumberFormat(locale.value, { style: 'unit', unit: units[power], unitDisplay: 'short', maximumFractionDigits: power ? 1 : 0 }).format(bytes / 1024 ** power)
}
/** Keeps a name or a size together inside a sentence in the other direction. */
const isolate = (text = '') => `\u2068${text}\u2069`
const address = (file: Attachment) => `/rest/api/3/attachment/content/${file.id}`
const images = ['image/png', 'image/jpeg', 'image/gif', 'image/webp']
const isImage = (file: Attachment) => images.includes(file.mimeType ?? '')
// Without thumbnails, a large picture would be loaded whole.
const hasPreview = (file: Attachment) => isImage(file) && (file.size ?? 0) <= 5 << 20

const limit = ref(0)
onMounted(async () => {
  try {
    const { data } = await api.GET('/rest/api/3/attachment/meta')
    if (data?.enabled) limit.value = data.uploadLimit ?? 0
  } catch {
    // Without the limit nothing can be added. The files are still there.
  }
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
      problems.value.push(t('attachment.tooLarge', { name, size: isolate(sizeText(limit.value)) }))
      continue
    }
    progress.value = t('attachment.uploading', { name })
    const body = new FormData()
    body.append('file', file)
    let ok = false
    try {
      // The generated type knows nothing of FormData.
      const { response } = await api.POST('/rest/api/3/issue/{issueIdOrKey}/attachments', {
        params: { path: { issueIdOrKey: props.issue } }, body: body as never, bodySerializer: (b) => b as unknown as FormData,
      })
      ok = response.ok
    } catch {
      ok = false
    }
    progress.value = ok ? t('attachment.added', { name }) : ''
    if (ok) added = true
    else problems.value.push(t('attachment.failed', { name }))
  }
  busy.value = false
  if (added) emit('changed')
}

const over = ref(false)
const holdsFiles = (event: DragEvent) => canAdd.value && !!event.dataTransfer?.types.includes('Files')
function drag(event: DragEvent) {
  if (!holdsFiles(event)) return
  event.preventDefault()
  over.value = true
}
function drop(event: DragEvent) {
  over.value = false
  if (!holdsFiles(event)) return
  event.preventDefault()
  void add([...event.dataTransfer!.files])
}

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
        <a v-if="hasPreview(file)" :href="address(file)" target="_blank" rel="noopener" tabindex="-1" aria-hidden="true" class="shrink-0">
          <img :src="address(file)" alt="" loading="lazy" class="size-12 rounded border border-hair object-cover" />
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
      <div role="alert"><p v-if="removeFailed" class="mt-3 font-bold text-accent">{{ `${t('error.title')}. ${t('error.text')}` }}</p></div>
      <template #footer>
        <AppButton @click="removing = false">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" @click="remove">{{ t('action.delete') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
