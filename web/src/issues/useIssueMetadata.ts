import { computed, ref, watch, type Ref } from 'vue'
import { useChoices, type Lists, type Option } from './choices'
import { peopleField } from './customFields'
import type { Fields, PageField } from './useIssue'

export function useIssueMetadata(key: () => string, fields: Ref<Fields>, canEdit: Ref<boolean>, screen: Ref<PageField[]>) {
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
  watch([key, () => fields.value.assignee?.accountId, () => fields.value.reporter?.accountId, () => fields.value.security?.id, () => fields.value.issuetype?.id, () => JSON.stringify(screen.value)], () => {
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
    const request = pending
    peopleFailed.value = false
    if (!canEdit.value || !custom.value.some(peopleField)) return
    const list = await people(fields.value.project?.id ?? '', null, issue)
    if (issue !== key() || request !== pending || !canEdit.value) return
    if (list) members.value = list.filter(o => o.value)
    else peopleFailed.value = true
  }
  watch([custom, canEdit], loadPeople)

  const page = computed(() => screen.value.filter(f => f.page).map(f => {
    const definition = custom.value.find(c => c.key === f.key)
    const field = definition ?? (f.kind ? { key: f.key, kind: f.kind, name: f.name!, options: [] } : undefined)
    return { ...f, field, edit: !!metadata.value?.order.includes(f.key) }
  }))
  const empty = computed(() => canEdit.value && page.value.some(f => f.field && !f.required && f.edit && fields.value[f.key] == null))
  const shown = computed(() => page.value.filter(f => !f.field || fields.value[f.key] != null || f.required || (f.edit && canEdit.value && showEmpty.value)))
  /** The fields in the order of the screen, for each part of the page. */
  const visible = computed(() => {
    const parts = { first: [] as typeof shown.value, text: [] as typeof shown.value, rest: [] as typeof shown.value }
    if (new Set(shown.value.map(f => f.tab)).size > 1) return { ...parts, text: shown.value }
    for (const f of shown.value) {
      const part = ['assignee', 'priority'].includes(f.key) ? 'first' : f.key === 'description' || f.field?.kind === 'textarea' ? 'text' : 'rest'
      parts[part].push(f)
    }
    return parts
  })

  return { showEmpty, editMetadata, loadMetadata, metadata, metaFailed, members, empty, visible }
}
