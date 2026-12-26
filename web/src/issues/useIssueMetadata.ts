import { computed, ref, watch, type Ref } from 'vue'
import { useChoices, type Lists, type Option } from './choices'
import { peopleField } from './customFields'
import type { Fields } from './useIssue'

export function useIssueMetadata(key: () => string, fields: Ref<Fields>, canEdit: Ref<boolean>) {
  const { forIssue, people } = useChoices()
  const showEmpty = ref(false)
  const metadata = ref<Lists>()
  const lookupFailed = ref(false)
  const peopleFailed = ref(false)
  const metaFailed = computed(() => lookupFailed.value || peopleFailed.value)
  const members = ref<Option[]>([])
  let pending: ReturnType<typeof forIssue>
  function loadMetadata() {
    if (peopleFailed.value) {
      void loadPeople()
      return
    }
    lookupFailed.value = false
    const request = forIssue(key())
    pending = request
    void request.then(result => {
      if (pending !== request || !key()) return
      metadata.value = result
      lookupFailed.value = !result
    })
  }
  watch(key, () => {
    metadata.value = undefined
    peopleFailed.value = false
    members.value = []
    showEmpty.value = false
    if (key()) loadMetadata()
  }, { immediate: true })
  function editMetadata() {
    if (lookupFailed.value) loadMetadata()
    return pending
  }

  const custom = computed(() => metadata.value?.custom ?? [])
  async function loadPeople() {
    const issue = key()
    peopleFailed.value = false
    if (!canEdit.value || !custom.value.some(peopleField)) return
    const list = await people(fields.value.project?.id ?? '')
    if (issue !== key() || !canEdit.value) return
    if (list) members.value = list.filter(o => o.value)
    else peopleFailed.value = true
  }
  watch([custom, canEdit], loadPeople)

  const empty = computed(() => canEdit.value && custom.value.some(f => fields.value[f.key] == null))
  const visible = computed(() => custom.value.filter(f => fields.value[f.key] != null || (canEdit.value && showEmpty.value)))
  const documents = computed(() => visible.value.filter(f => f.kind === 'textarea'))
  const details = computed(() => visible.value.filter(f => f.kind !== 'textarea'))

  return { showEmpty, editMetadata, loadMetadata, metadata, metaFailed, members, empty, documents, details }
}
