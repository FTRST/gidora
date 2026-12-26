<script setup lang="ts">
import { nextTick, ref, shallowRef, watch } from 'vue'
import { api, type Schemas } from '../api/client'
import { useNames } from './names'
import { useChoices } from './choices'
import IssueDialog from './IssueDialog.vue'
import type { Errors, Fields } from './useIssue'

const { lists } = useChoices()
const name = useNames()
const destination = ref('')
const missing = ref(false)
const open = ref(false)
const issue = shallowRef<{ key: string; fields: Fields; move: string }>()
let saved = false

function show(key: string, fields: Fields, move: string) {
  issue.value = { key, fields, move }
  destination.value = ''
  missing.value = false
  saved = false
  open.value = true
  return new Promise<boolean>(resolve => {
    watch(open, async () => {
      await nextTick()
      await nextTick()
      resolve(saved)
    }, { once: true })
  })
}
defineExpose({ show })

async function metadata() {
  const requested = issue.value!
  const { key, move } = requested
  try {
    const { data, response } = await api.GET('/rest/api/3/issue/{issueIdOrKey}/transitions', {
      params: { path: { issueIdOrKey: key }, query: { transitionId: move, expand: 'transitions.fields' } },
    })
    if (issue.value !== requested) return
    missing.value = response.status === 404
    const current = data?.transitions?.[0]
    if (current?.hasScreen && current.fields) {
      destination.value = name('status', current.to?.name)
      return lists(Object.values(current.fields))
    }
  } catch {
    return
  }
}

async function save({ comment, ...fields }: Partial<Fields>, visibility?: Schemas['Visibility']): Promise<Errors | undefined> {
  const { key, move } = issue.value!
  try {
    const { response, error } = await api.POST('/rest/api/3/issue/{issueIdOrKey}/transitions', {
      params: { path: { issueIdOrKey: key } }, body: { transition: { id: move }, fields, ...(comment ? { update: { comment: [{ add: { body: comment, ...(visibility && { visibility }) } }] } } : {}) },
    })
    missing.value = response.status === 404
    if (!response.ok) return (error as { errors?: Errors } | undefined)?.errors ?? {}
    saved = true
  } catch {
    return {}
  }
}
</script>

<template>
  <IssueDialog v-if="issue" v-model:open="open" moving :missing="missing" :destination="destination" :issue="{ ...issue, metadata, save, canAssign: true }" />
</template>
