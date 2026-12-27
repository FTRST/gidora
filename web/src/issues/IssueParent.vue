<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import { levels } from './levels'
import ParentPicker from './ParentPicker.vue'
import type { Errors, Fields } from './useIssue'

// The issue that this one belongs to: an epic, or the issue of a sub-task.
const props = defineProps<{ fields: Fields; save?: (changed: Partial<Fields>) => Promise<Errors | undefined> }>()
const { t } = useI18n()
const parent = computed(() => props.fields.parent)
const current = computed(() => parent.value ? { value: parent.value.key!, label: `${parent.value.key} ${parent.value.fields?.summary}` } : undefined)
const open = ref(false)
const chosen = ref('')
const query = ref('')
const error = ref('')
const failed = ref(false)
let busy = false

function start() {
  chosen.value = parent.value?.key ?? ''
  query.value = error.value = ''
  failed.value = false
  open.value = true
}
async function submit() {
  if (busy || !props.save) return
  error.value = ''
  failed.value = false
  if (chosen.value === (parent.value?.key ?? '')) {
    open.value = false
    return
  }
  if (!chosen.value && props.fields.issuetype?.hierarchyLevel === levels.subtask) {
    error.value = t('parent.missing')
    return focusError('#parent-form')
  }
  busy = true
  const errors = await props.save({ parent: chosen.value ? { key: chosen.value } : null } as Partial<Fields>)
  busy = false
  if (!errors) open.value = false
  else if (errors.parent) {
    error.value = t('parent.refused')
    void focusError('#parent-form')
  } else failed.value = true
}
</script>

<template>
  <div class="min-w-0">
    <p class="text-sm text-muted">{{ t('parent.title') }}</p>
    <RouterLink v-if="parent" :to="`/browse/${parent.key}`" class="flex min-h-11 items-center text-accent underline wrap-anywhere hover:text-accent-hover">
      <span class="min-w-0"><bdi class="font-bold">{{ parent.key }}</bdi> <bdi>{{ parent.fields?.summary }}</bdi></span>
    </RouterLink>
    <AppButton v-if="save" @click="start">{{ t(parent ? 'parent.change' : 'parent.choose') }}</AppButton>
    <p v-else-if="!parent" class="flex min-h-11 items-center text-muted">{{ t('issue.none') }}</p>
    <AppDialog v-model:open="open" :title="t(parent ? 'parent.change' : 'parent.choose')" :dirty="chosen !== (parent?.key ?? '') || !!query">
      <form v-if="open" id="parent-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
        <ParentPicker v-model="chosen" v-model:query="query" explain :project="fields.project!.id!" :type="fields.issuetype!.id!" :current="current" :error="error" />
        <p role="alert" class="font-bold text-accent">{{ failed ? t('issue.saveFailed') : '' }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="parent-form" variant="primary">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </div>
</template>
