<script setup lang="ts">
import { nextTick, onMounted, ref, useId, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useUnsaved } from '../app/unsaved'
import AppButton from './AppButton.vue'
import IconButton from './IconButton.vue'

// The one dialog. Only the X, Escape and its own buttons close it: a click
// outside does nothing. With `dirty`, the X and Escape ask first. `side` makes
// it a full-height panel at the start edge. `wide` is for long forms. The footer
// gets `close`, which asks first like the X.
const props = defineProps<{ title: string; dirty?: boolean; side?: boolean; wide?: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const id = useId()
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const body = useTemplateRef<HTMLElement>('body')
const asking = ref(false)
useUnsaved(() => open.value && !!props.dirty)

// The browser traps focus, makes the page behind inert and gives focus back.
async function sync() {
  await nextTick()
  if (!dialog.value) return
  if (open.value && !dialog.value.open) {
    asking.value = false
    dialog.value.showModal()
    body.value?.querySelector<HTMLElement>('input:enabled, select:enabled, textarea:enabled, a[href]')?.focus()
  } else if (!open.value && dialog.value.open) dialog.value.close()
}
watch(open, sync)
onMounted(sync)

function requestClose() {
  if (props.dirty) asking.value = true
  else open.value = false
}
</script>

<template>
  <dialog
    ref="dialog"
    :aria-labelledby="id"
    :class="side ? 'h-dvh max-h-none w-72 max-w-none border-e-4' : ['m-auto max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] rounded border', wide ? 'max-w-3xl' : 'max-w-xl']"
    class="flex-col border-rule bg-bg text-ink backdrop:bg-black/50 open:flex"
    @cancel.prevent="requestClose"
    @close="open = false"
  >
    <header class="flex items-center gap-4 p-4">
      <h2 :id="id" class="min-w-0 grow text-lg">{{ title }}</h2>
      <IconButton icon="close" :label="t('action.close')" @click="requestClose" />
    </header>
    <div ref="body" class="min-h-0 grow overflow-y-auto px-4 pt-1 pb-4"><slot /></div>
    <footer v-if="asking" role="alert" class="flex flex-wrap items-center justify-end gap-2 border-t border-rule bg-accent-soft p-4">
      <p class="grow font-bold">{{ t('dialog.discardQuestion') }}</p>
      <AppButton @click="asking = false">{{ t('dialog.keepEditing') }}</AppButton>
      <AppButton variant="danger" @click="open = false">{{ t('dialog.discard') }}</AppButton>
    </footer>
    <footer v-else-if="$slots.footer" class="flex flex-wrap items-center justify-end gap-2 border-t border-rule p-4"><slot name="footer" :close="requestClose" /></footer>
  </dialog>
</template>
