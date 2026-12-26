import { createPinia } from 'pinia'
import { createApp, h } from 'vue'
import { expect, it } from 'vitest'
import { i18n } from '../i18n'
import type { Doc, Node } from './doc'
import RichText from './RichText'

function show(...content: Node[]) {
  const root = document.createElement('div')
  createApp({ render: () => h(RichText, { doc: { type: 'doc', version: 1, content } as unknown as Doc }) }).use(i18n).use(createPinia()).mount(root)
  return root
}
const linked = (href: string): Node => ({ type: 'paragraph', content: [{ type: 'text', text: 'x', marks: [{ type: 'link', attrs: { href } }] }] })

it('links only to addresses that are safe', () => {
  expect(show(linked('https://example.com')).querySelector('a')?.getAttribute('href')).toBe('https://example.com')
  for (const href of ['javascript:alert(1)', ' javascript:alert(1)', 'data:text/html,x', '//example.com']) {
    expect(show(linked(href)).querySelector('a'), href).toBeNull()
  }
})

it('shows text as text, never as HTML', () => {
  const root = show({ type: 'paragraph', content: [{ type: 'text', text: '<img src=x>' }] })
  expect(root.querySelector('img')).toBeNull()
  expect(root.textContent).toBe('<img src=x>')
})

it('has a placeholder for what it does not know, and shows the rest', () => {
  const root = show({ type: 'table', content: [] }, { type: 'paragraph', content: [{ type: 'mention', attrs: { text: '@Ada' } }] })
  expect(root.textContent).toBe('This content can’t be shown here yet.@Ada')
})
