import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'

/** Keeps a name or a size together inside a sentence in the other direction. */
export const isolate = (text = '') => `\u2068${text}\u2069`

export function useFileSizes() {
  const { t, locale } = useI18n()
  const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte']
  function sizeText(bytes: number) {
    const power = bytes < 1024 ? 0 : Math.min(3, Math.floor(Math.log2(bytes) / 10))
    return new Intl.NumberFormat(locale.value, { style: 'unit', unit: units[power], unitDisplay: 'short', maximumFractionDigits: power ? 1 : 0 }).format(bytes / 1024 ** power)
  }
  const tooLarge = (file: File, limit: number) => t('attachment.tooLarge', { name: isolate(file.name), size: isolate(sizeText(limit)) })
  return { sizeText, tooLarge }
}

export async function uploadLimit() {
  try {
    const { data } = await api.GET('/rest/api/3/attachment/meta')
    if (data) return data.enabled ? data.uploadLimit : 0
  } catch {
    return
  }
}

/** Adds one file. Returns nothing if that failed. */
export async function upload(issueIdOrKey: string, file: File, signal?: AbortSignal) {
  const body = new FormData()
  body.append('file', file)
  try {
    // The generated type knows nothing of FormData.
    const { data } = await api.POST('/rest/api/3/issue/{issueIdOrKey}/attachments', {
      params: { path: { issueIdOrKey } }, body: body as never, bodySerializer: (b) => b as unknown as FormData, signal,
    })
    return data?.[0]
  } catch {
    return
  }
}

export function useFileDrop(canAdd: () => boolean, add: (files: File[]) => void) {
  const over = ref(false)
  const holdsFiles = (event: DragEvent) => canAdd() && !!event.dataTransfer?.types.includes('Files')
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
  return { over, drag, drop }
}
