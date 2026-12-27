<script setup lang="ts" generic="T extends string">
import { nextTick, ref, useTemplateRef } from 'vue'
import AppIcon, { type IconName } from './AppIcon.vue'
import IconButton from './IconButton.vue'

// A button that opens a list with one current choice. Without a model, the
// list holds actions, and `choose` says which one was used.
const props = defineProps<{ icon: IconName; label: string; options: readonly { value: T; label: string; lang?: string }[]; modelValue?: T }>()
const emit = defineEmits<{ 'update:modelValue': [value: T]; choose: [value: T] }>()
const open = ref(false)
const root = useTemplateRef<HTMLElement>('root')
const button = useTemplateRef('button')

const items = () => [...(root.value?.querySelectorAll<HTMLElement>('[role^=menuitem]') ?? [])]
async function show() {
  open.value = true
  await nextTick()
  items()[Math.max(0, props.options.findIndex((o) => o.value === props.modelValue))]?.focus()
}
function hide() {
  open.value = false
  button.value?.focus()
}
function choose(value: T) {
  // First, so that a dialog can give the focus back to the button.
  hide()
  if (props.modelValue === undefined) emit('choose', value)
  else emit('update:modelValue', value)
}
function move(event: KeyboardEvent) {
  const all = items()
  const at = all.indexOf(document.activeElement as HTMLElement)
  const to = { ArrowDown: (at + 1) % all.length, ArrowUp: (at - 1 + all.length) % all.length, Home: 0, End: all.length - 1 }[event.key]
  if (to === undefined) return
  event.preventDefault()
  all[to]?.focus()
}
function onFocusOut(event: FocusEvent) {
  if (!root.value?.contains(event.relatedTarget as Node | null)) open.value = false
}
</script>

<template>
  <div ref="root" class="relative flex" @focusout="onFocusOut" @keydown.esc="open && hide()">
    <IconButton ref="button" :icon="icon" :label="label" aria-haspopup="menu" :aria-expanded="open" @mousedown.prevent @click="open ? hide() : show()" />
    <div
      v-if="open"
      role="menu"
      :aria-label="label"
      class="absolute end-0 top-full z-10 mt-1 grid w-max max-w-[calc(100vw-2rem)] min-w-48 rounded border border-rule bg-bg p-1 text-ink shadow-lg"
      @keydown="move"
    >
      <button
        v-for="o in options"
        :key="o.value"
        type="button"
        :role="modelValue === undefined ? 'menuitem' : 'menuitemradio'"
        tabindex="-1"
        :aria-checked="modelValue === undefined ? undefined : o.value === modelValue"
        :lang="o.lang"
        class="flex min-h-11 cursor-pointer items-center gap-2 rounded px-3 text-start hover:bg-tag aria-checked:font-bold"
        @click="choose(o.value)"
      >
        <AppIcon v-if="modelValue !== undefined" name="check" :class="o.value === modelValue ? 'text-selected-ink' : 'invisible'" />{{ o.label }}
      </button>
    </div>
  </div>
</template>
