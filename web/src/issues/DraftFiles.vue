<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { catchFocus } from '../app/focus'
import FileButton from '../ui/FileButton.vue'
import IconButton from '../ui/IconButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import AppButton from '../ui/AppButton.vue'
import { isolate, uploadLimit, useFileDrop, useFileSizes } from './attachments'

const props = defineProps<{ allowed: boolean; loading: boolean }>()
const files = defineModel<File[]>({ required: true })
const { t, n } = useI18n()
const { sizeText, tooLarge } = useFileSizes()
const root = useTemplateRef('root')
const limit = ref<number>()
const pending = ref(false)
const problems = ref<string[]>([])
const canAdd = computed(() => props.allowed && (limit.value ?? 0) > 0)
const { over, drag, drop } = useFileDrop(() => canAdd.value, choose)
// The metadata only gives the size limit.
const maxFiles = 20

async function load() {
  pending.value = true
  limit.value = await uploadLimit()
  pending.value = false
}
onMounted(load)

function choose(chosen: File[]) {
  if (!canAdd.value || !limit.value) return
  problems.value = []
  const next = [...files.value]
  for (const file of chosen) {
    if (file.size > limit.value) problems.value.push(tooLarge(file, limit.value))
    else if (next.length >= maxFiles) problems.value.push(t('attachment.tooMany', { name: isolate(file.name), count: n(maxFiles) }, maxFiles))
    else next.push(file)
  }
  files.value = next
}

function remove(index: number) {
  files.value = files.value.filter((_, i) => i !== index)
  problems.value = []
  void catchFocus(() => root.value?.querySelector<HTMLElement>(props.allowed ? '[data-add-files]' : 'button')
    ?? document.querySelector('#issue-form :is(select, [role=combobox])'))
}
</script>

<template>
  <section v-if="files.length || (allowed && limit !== 0)" ref="root" class="min-w-0 rounded outline-offset-2"
    :class="over && 'outline-2 outline-dashed outline-accent'" :aria-label="t('attachment.title')"
    @dragover="drag" @dragleave="over = false" @drop="drop">
    <h3 class="mb-2">{{ t('attachment.title') }}</h3>
    <ul v-if="files.length" class="mb-3">
      <li v-for="(file, i) in files" :key="i" class="flex items-center gap-3 border-b border-hair py-2">
        <div class="min-w-0 grow wrap-anywhere">
          <bdi>{{ file.name }}</bdi>
          <p class="text-sm text-muted"><bdi>{{ sizeText(file.size) }}</bdi></p>
        </div>
        <IconButton dir="auto" icon="close" :label="t('custom.remove', { name: file.name })" @click="remove(i)" />
      </li>
    </ul>
    <LoadingSpinner v-if="pending" />
    <template v-else-if="canAdd">
      <FileButton data-add-files @choose="choose">{{ t('attachment.add') }}</FileButton>
      <p class="mt-2 text-sm text-muted">{{ t('attachment.hint', { size: isolate(sizeText(limit!)) }) }}</p>
    </template>
    <template v-else-if="allowed && limit === undefined">
      <p role="alert">{{ t('attachment.settingsFailed') }}</p>
      <AppButton @click="load">{{ t('error.retry') }}</AppButton>
    </template>
    <p v-else-if="!loading" role="alert" tabindex="-1" class="font-bold text-accent">{{ t('attachment.unavailable') }}</p>
    <div role="alert"><p v-for="(problem, n) in problems" :key="n" class="font-bold wrap-anywhere text-accent">{{ problem }}</p></div>
  </section>
</template>
