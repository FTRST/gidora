import { createPinia } from 'pinia'
import { createApp, h, nextTick, type Component } from 'vue'
import { expect, it, vi } from 'vitest'
import { i18n } from '../i18n'
import CustomControl from './CustomControl.vue'
import CustomField from './CustomField.vue'
import CustomFields from './CustomFields.vue'
import type { Custom } from './customFields'

// The real editor needs a browser to lay out its text. This one only says which
// place it was given, which decides whom its text can mention.
vi.mock('../richtext/RichTextEditor.vue', async () => {
  const vue = await import('vue')
  return {
    default: vue.defineComponent({
      props: { modelValue: Object, place: Object },
      emits: ['update:modelValue'],
      setup: (props) => () => vue.h('div', { 'data-place': JSON.stringify(props.place ?? null) }),
    }),
  }
})

const notes: Custom = { key: 'customfield_1', name: 'Notes', kind: 'textarea', options: [] }
const issue = { issueKey: 'DEMO-1' }

function mount(component: Component, props: Record<string, unknown>) {
  const root = document.createElement('div')
  // The button for editing looks up RouterLink, which only the router brings.
  createApp({ render: () => h(component, props) }).use(i18n).use(createPinia()).component('RouterLink', {}).mount(root)
  return root
}
/** The place that the editor of the long text got. */
const placeIn = (root: HTMLElement) => JSON.parse(root.querySelector('[data-place]')!.getAttribute('data-place')!)

it('gives a long text its place, and none where the form has none', () => {
  expect(placeIn(mount(CustomControl, { field: notes, members: [], modelValue: null, place: issue }))).toEqual(issue)
  expect(placeIn(mount(CustomControl, { field: notes, members: [], modelValue: null }))).toBeNull()
})

it('passes the place of a form on to its long texts', () => {
  const project = { projectKey: '10000' }
  const form = mount(CustomFields, { order: [notes.key], required: [notes.key], fields: [notes], members: [], errors: {}, place: project })
  expect(placeIn(form)).toEqual(project)
})

it('passes the place of an issue on when a long text is edited on its page', async () => {
  const page = mount(CustomField, { field: notes, value: null, members: [], place: issue, save: async () => undefined })
  page.querySelector<HTMLElement>('[data-edit]')!.click()
  await nextTick()
  expect(placeIn(page)).toEqual(issue)
})
