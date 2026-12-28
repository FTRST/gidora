<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { typeIcons } from '../issues/typeIcons'
import FileButton from '../ui/FileButton.vue'
import IconChoice from '../ui/IconChoice.vue'

// Chooses a project's picture: the first letter of the name (drawing 1), another
// drawing, or the upload the project shows already. With a project, a new
// picture can be uploaded too; it becomes the choice, and saving shows it.
const props = defineProps<{ name: string; upload?: { id: number; url?: string }; project?: string }>()
const model = defineModel<number>({ required: true })
const { t } = useI18n()
/** The server takes 2 MB at most; a larger file is refused here at once. */
const largest = 2 * 1024 * 1024
const added = ref<{ id: number; url?: string }[]>([])
const busy = ref(false)
const problem = ref('')
watch(() => props.project, () => {
  added.value = []
  problem.value = ''
})
const uploads = computed(() => [...(props.upload ? [props.upload] : []), ...added.value.filter((a) => a.id !== props.upload?.id)])
const options = computed(() => [
  { value: 1, label: t('project.pictureLetter'), text: [...props.name.trim()][0]?.toLocaleUpperCase() ?? '?' },
  ...uploads.value.map((u, i) => ({ value: u.id, label: uploads.value.length > 1 ? t('project.pictureUploadedNumber', { number: i + 1 }) : t('project.pictureUploaded'), image: u.url })),
  ...typeIcons.slice(1).map((x, i) => ({ value: i + 2, label: t(x.label), icon: x.icon })),
])

async function choose([file]: File[]) {
  if (!file || busy.value || !props.project) return
  problem.value = ''
  if (file.size > largest) {
    problem.value = t('project.pictureTooLarge')
    return
  }
  busy.value = true
  try {
    // The picture goes as it is, not in a form: the generated type knows nothing of files.
    const { data, response } = await api.POST('/rest/api/3/project/{projectIdOrKey}/avatar2', {
      params: { path: { projectIdOrKey: props.project } }, body: file as never, bodySerializer: (b) => b as unknown as Blob,
      headers: { 'Content-Type': file.type || 'application/octet-stream' },
    })
    const id = Number(data?.id)
    if (data && Number.isInteger(id)) {
      added.value = [...added.value, { id, url: data.urls?.['48x48'] }]
      model.value = id
    } else problem.value = t(response.status === 413 ? 'project.pictureTooLarge' : response.status === 400 ? 'project.pictureWrong' : 'project.pictureFailed')
  } catch {
    problem.value = t('project.pictureFailed')
  }
  busy.value = false
}
</script>

<template>
  <IconChoice v-model="model" :label="t('project.picture')" :options="options" />
  <div v-if="project" class="grid justify-items-start gap-1 pb-4">
    <FileButton single accept="image/png,image/jpeg,image/gif" :aria-busy="busy" @choose="choose">{{ t('project.pictureUpload') }}</FileButton>
    <p class="text-muted">{{ t('project.pictureUploadHint') }}</p>
    <p role="alert" class="font-bold text-accent">{{ problem }}</p>
  </div>
</template>
