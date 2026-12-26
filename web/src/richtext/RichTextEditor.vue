<script setup lang="ts">
import { toggleMark } from 'prosemirror-commands'
import { EditorState, type Command } from 'prosemirror-state'
import { EditorView, type NodeView } from 'prosemirror-view'
import type { Node as EditorNode } from 'prosemirror-model'
import { computed, inject, onBeforeUnmount, onMounted, provide, ref, shallowRef, useTemplateRef, watch, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import type { IconName } from '../ui/AppIcon.vue'
import AppButton from '../ui/AppButton.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import IconButton from '../ui/IconButton.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import { fieldKey } from '../ui/field'
import { around, asAddress, currentLink, currentStyle, hasMark, inCode, indent, outdent, plugins, setLink, setStyle, startMention, toggleList, toggleQuote, typedMention } from './commands'
import { inlineText, type Doc, type Node } from './doc'
import MentionList from './MentionList.vue'
import { usePeople, type Person, type Place } from './people'
import './richtext.css'
import { fromEditor, schema, toEditor } from './schema'

// Edits a document. Use it inside a FormField, and only for a document that
// `toEditor` can take. It reads the value once, when it appears.
const model = defineModel<Doc | null>({ required: true })
// Without a place, it offers nobody to mention.
const props = defineProps<{ place?: Place }>()
const { t } = useI18n()
const people = usePeople()
const field = inject(fieldKey)
provide(fieldKey, undefined) // the field's label is for the text, not for the tools
const root = useTemplateRef<HTMLElement>('root')
const page = useTemplateRef<HTMLElement>('page')
const { nodes: n, marks: m } = schema

function start() {
  const doc = toEditor(model.value) ?? toEditor(null)!
  // A line to go on writing below a table, for example. It isn't saved if empty.
  const more = doc.lastChild!.isTextblock ? doc : doc.copy(doc.content.addToEnd(n.paragraph!.create()))
  return EditorState.create({ doc: more, plugins })
}
const state = shallowRef(start())
let view: EditorView | undefined

const chooser = useTemplateRef<InstanceType<typeof MentionList>>('chooser')
const focused = ref(false)
const dismissed = ref<number>()
const mentioning = computed(() => (props.place && focused.value ? typedMention(state.value) : undefined))
watch(() => mentioning.value?.from, (from) => {
  if (from !== dismissed.value) dismissed.value = undefined
})
const typed = computed(() => (mentioning.value?.from === dismissed.value ? undefined : mentioning.value))
const at = computed(() => {
  if (!typed.value || !view || !root.value) return { left: 0, top: 0 }
  const { left, bottom } = view.coordsAtPos(typed.value.from)
  const box = root.value.getBoundingClientRect()
  return { left: Math.max(0, Math.min(left - box.left, box.width - 288)), top: bottom - box.top }
})
function choose(person: Person) {
  const { from, to } = typed.value!
  people.remember(person)
  const tr = state.value.tr.replaceWith(from, to, [n.mention!.create({ id: person.id, text: `@${person.name}` }), schema.text(' ')])
  view!.dispatch(tr.scrollIntoView())
  view!.focus()
}

function placeholder(tag: 'span' | 'div') {
  return (node: EditorNode): NodeView => {
    const dom = document.createElement(tag)
    const text = inlineText(node.attrs.json as Node)
    if (text === undefined) dom.className = 'unknown'
    dom.textContent = text ?? t('richText.unknown')
    return { dom }
  }
}

function mention(node: EditorNode): NodeView {
  const dom = document.createElement('bdi')
  dom.dataset.mention = node.attrs.id ?? ''
  const stop = watchEffect(() => {
    const name = people.nameOf(node.attrs.id)
    dom.textContent = name === undefined ? (node.attrs.text ?? '@') : `@${name}`
  })
  return { dom, ignoreMutation: () => true, destroy: stop }
}

onMounted(() => {
  view = new EditorView(page.value!, {
    state: state.value,
    nodeViews: { mention, unknownInline: placeholder('span'), unknownBlock: placeholder('div') },
    attributes: () => ({
      class: 'rich-text',
      role: 'textbox',
      'aria-multiline': 'true',
      ...(field && { id: field.id, 'aria-label': field.label.value, 'aria-invalid': String(field.invalid.value) }),
      ...(field?.describedBy.value && { 'aria-describedby': field.describedBy.value }),
      ...(props.place && { 'aria-autocomplete': 'list', 'aria-haspopup': 'listbox' }),
      ...(chooser.value?.shown && { 'aria-controls': chooser.value.id }),
      ...(chooser.value?.active && { 'aria-activedescendant': chooser.value.active }),
    }),
    dispatchTransaction(tr) {
      state.value = state.value.apply(tr)
      view!.updateState(state.value)
      if (!tr.docChanged) return
      model.value = fromEditor(state.value.doc)
      // Tell the form around it, as a normal input would.
      root.value?.dispatchEvent(new Event('input', { bubbles: true }))
    },
    handleKeyDown(_view, event) {
      if (!typed.value || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return false
      if (event.key === 'Escape' && chooser.value?.shown) {
        event.stopPropagation() // a dialog around the editor stays open
        dismissed.value = typed.value.from
        return true
      }
      return chooser.value?.press(event.key) ?? false
    },
    handleDOMEvents: { focus: () => void (focused.value = true), blur: () => void (focused.value = false) },
    // Pasting only an address makes a link, of the selected text if there is any.
    handlePaste(_view, event) {
      const text = event.clipboardData?.getData('text/plain').trim() ?? ''
      return /^https?:\/\/\S+$/.test(text) && !inCode(state.value) && run(setLink(text))
    },
  })
})
onBeforeUnmount(() => view?.destroy())
watch(() => [field?.label.value, field?.invalid.value, field?.describedBy.value, chooser.value?.shown, chooser.value?.active], () => view?.setProps({}))

function run(command: Command) {
  const done = command(state.value, view!.dispatch)
  view!.focus()
  return done
}

interface Tool {
  icon: IconName
  label: string
  command?: Command
  pressed?: boolean
  disabled?: boolean
}
const tools = computed<Tool[]>(() => {
  const s = state.value
  const code = inCode(s)
  const list = around(s, n.bulletList!, n.orderedList!)?.node.type
  const mark = (icon: IconName, label: string, type: keyof typeof m) => ({ icon, label, command: toggleMark(m[type]!), pressed: hasMark(s, m[type]!), disabled: code })
  return [
    mark('bold', t('editor.bold'), 'strong'),
    mark('italic', t('editor.italic'), 'em'),
    mark('strike', t('editor.strike'), 'strike'),
    mark('code', t('editor.code'), 'code'),
    { icon: 'link', label: t('editor.link'), pressed: !!currentLink(s), disabled: code },
    ...(props.place ? [{ icon: 'at' as const, label: t('editor.mention'), command: startMention, disabled: code }] : []),
    { icon: 'bullets', label: t('editor.bullets'), command: toggleList(n.bulletList!), pressed: list === n.bulletList },
    { icon: 'numbers', label: t('editor.numbers'), command: toggleList(n.orderedList!), pressed: list === n.orderedList },
    { icon: 'outdent', label: t('editor.outdent'), command: outdent, disabled: !outdent(s) },
    { icon: 'indent', label: t('editor.indent'), command: indent, disabled: !indent(s) },
    { icon: 'quote', label: t('editor.quote'), command: toggleQuote, pressed: !!around(s, n.blockquote!) },
  ]
})

const style = computed({ get: () => currentStyle(state.value), set: (value) => run(setStyle(value)) })
const styles = computed(() => [
  { value: 'text', label: t('editor.text') },
  ...[1, 2, 3, 4, 5, 6].filter((level) => level < 4 || style.value === String(level)).map((level) => ({ value: String(level), label: t('editor.heading', { level }) })),
  { value: 'code', label: t('editor.codeBlock') },
])

// A toolbar is one stop for Tab. The arrow keys move inside it.
const current = ref(0)
function move(event: KeyboardEvent) {
  const buttons = [...(event.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>('button')]
  const forward = document.documentElement.dir === 'rtl' ? 'ArrowLeft' : 'ArrowRight'
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
  event.preventDefault()
  const step = event.key === forward ? 1 : buttons.length - 1
  let to = current.value
  do to = (to + step) % buttons.length
  while (buttons[to]!.disabled && to !== current.value)
  current.value = to
  buttons[to]!.focus()
}
// A disabled button can't take focus, so then the first other one is the stop.
const stop = computed(() => (tools.value[current.value]?.disabled ? tools.value.findIndex((tool) => !tool.disabled) : current.value))

const linking = ref(false)
const address = ref('')
const addressError = ref('')
const linkRow = useTemplateRef<HTMLElement>('linkRow')
function use(tool: Tool, index: number) {
  current.value = index
  if (tool.command) return run(tool.command)
  address.value = currentLink(state.value)?.href ?? ''
  addressError.value = ''
  linking.value = !linking.value
}
watch(linkRow, (row) => row?.querySelector('input')?.focus())
function closeLink() {
  linking.value = false
  view?.focus()
}
function applyLink(href = asAddress(address.value)) {
  if (!href) {
    addressError.value = t('editor.linkWrong')
    return
  }
  linking.value = false
  run(setLink(href))
}
function removeLink() {
  linking.value = false
  run(setLink(null))
}
</script>

<template>
  <div ref="root" class="relative rounded border bg-bg focus-within:outline-3 focus-within:outline-offset-2 focus-within:outline-focus" :class="field?.invalid.value ? 'border-accent' : 'border-rule'">
    <div class="flex flex-wrap items-center gap-1 border-b border-hair p-1">
      <div class="w-36"><SelectInput v-model="style" :options="styles" :aria-label="t('editor.style')" /></div>
      <div role="toolbar" :aria-label="t('editor.tools')" class="flex flex-wrap" @keydown="move">
        <IconButton
          v-for="(tool, i) in tools"
          :key="tool.icon"
          :icon="tool.icon"
          :label="tool.label"
          :aria-pressed="tool.pressed"
          :disabled="tool.disabled"
          :tabindex="i === stop ? 0 : -1"
          @mousedown.prevent
          @click="use(tool, i)"
        />
      </div>
    </div>
    <div v-if="linking" ref="linkRow" class="border-b border-hair px-3 pt-2" @keydown.esc.stop.prevent="closeLink" @keydown.enter="($event.target as HTMLElement).tagName === 'INPUT' && ($event.preventDefault(), applyLink())">
      <FormRow>
        <FormField :label="t('editor.linkAddress')" :error="addressError"><TextInput v-model="address" dir="ltr" autocomplete="off" inputmode="url" /></FormField>
        <FormActions>
          <AppButton @click="applyLink()">{{ t('editor.linkSet') }}</AppButton>
          <AppButton v-if="currentLink(state)" @click="removeLink">{{ t('editor.linkRemove') }}</AppButton>
          <AppButton v-else @click="closeLink">{{ t('action.cancel') }}</AppButton>
        </FormActions>
      </FormRow>
    </div>
    <div ref="page" />
    <MentionList v-if="typed && place" ref="chooser" :place="place" :query="typed.query" :left="at.left" :top="at.top" @choose="choose" />
  </div>
</template>
