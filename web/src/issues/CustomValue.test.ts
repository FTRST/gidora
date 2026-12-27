import { createPinia, setActivePinia } from 'pinia'
import { createApp, h } from 'vue'
import { expect, it } from 'vitest'
import { i18n } from '../i18n'
import { usePeople } from '../richtext/people'
import CustomValue from './CustomValue.vue'

it('shows a mention in a long text with the current name, as the description does', () => {
  const pinia = createPinia()
  setActivePinia(pinia)
  usePeople().remember({ id: 'mei', name: 'Mei Tanaka' })
  const field = { key: 'customfield_1', name: 'Notes', kind: 'textarea', options: [] }
  const value = { type: 'doc', version: 1, content: [{ type: 'paragraph', content: [{ type: 'mention', attrs: { id: 'mei', text: '@Old name' } }] }] }
  const root = document.createElement('div')
  createApp({ render: () => h(CustomValue, { field, value }) }).use(i18n).use(pinia).mount(root)
  expect(root.querySelector('[data-mention]')?.textContent).toBe('@Mei Tanaka')
})
