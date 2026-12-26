import { EditorState, TextSelection } from 'prosemirror-state'
import { describe, expect, it } from 'vitest'
import { asAddress, currentLink, goBelow, insertPicture, setLink, typedMention, toggleList, toggleQuote } from './commands'
import { textLength, type Doc, type Node } from './doc'
import { fromEditor, pictureNode, schema, toEditor } from './schema'

const doc = (...content: Node[]) => ({ type: 'doc', version: 1, content }) as unknown as Doc
const t = (text: string, ...marks: Node['marks'] & object): Node => ({ type: 'text', text, ...(marks.length > 0 && { marks }) })
const p = (...content: Node[]): Node => ({ type: 'paragraph', content })
const li = (...content: Node[]): Node => ({ type: 'listItem', content })
const picture = (attrs: object = {}, id = '10000'): Node => ({ type: 'mediaSingle', attrs: { layout: 'center' }, content: [{ type: 'media', attrs: { type: 'file', id, collection: '', ...attrs } }] })
const link = (href: string) => ({ type: 'link', attrs: { href } })

describe('a document that is opened and saved', () => {
  it.each<[string, Node]>([
    ['marks', p(t('a', { type: 'strong' }), t('b', { type: 'em' }), t('c', { type: 'strike' }), t('d', { type: 'code' }), t('e', link('https://example.com')))],
    ['a line break', p(t('a'), { type: 'hardBreak' }, t('b'))],
    ['a heading', { type: 'heading', attrs: { level: 5 }, content: [t('a')] }],
    ['nested lists', { type: 'bulletList', content: [li(p(t('a')), { type: 'orderedList', attrs: { order: 3 }, content: [li(p(t('b')))] })] }],
    ['a quote', { type: 'blockquote', content: [p(t('a')), p(t('b'))] }],
    ['code', { type: 'codeBlock', attrs: { language: 'go' }, content: [t('a\n\nb')] }],
    ['a divider', { type: 'rule' }],
    ['a table', { type: 'table', attrs: { layout: 'wide' }, content: [{ type: 'tableRow', content: [] }] }],
    ['a picture', picture({ alt: 'A button' })],
    ['more on a picture', { ...picture({ width: 20, occurrenceKey: 'x' }), attrs: { layout: 'wide', width: 50 }, marks: [{ type: 'border' }] }],
    ['a picture with an empty text', picture({ alt: '' })],
    ['a picture with a caption', { type: 'mediaSingle', content: [...picture().content!, { type: 'caption', content: [t('Below')] }] }],
    ['several files', { type: 'mediaGroup', content: [...picture().content!, ...picture().content!] }],
    ['a node with the name of ours', { type: 'picture', attrs: { json: 1 } }],
    ['a mention', p(t('Ask '), { type: 'mention', attrs: { id: '1', text: '@Ada' } })],
    ['more on a mention', p({ type: 'mention', attrs: { id: '1', text: '@Ada', accessLevel: 'CONTAINER' } }, { type: 'mention', attrs: { text: '@Ada' } })],
    ['unknown marks', p(t('a', { type: 'underline' }, { type: 'textColor', attrs: { color: '#ff0000' } }))],
    ['unknown attributes', { type: 'paragraph', attrs: { localId: '1' }, marks: [{ type: 'alignment', attrs: { align: 'center' } }], content: [t('a')] }],
    ['a link with more attributes', p(t('a', { type: 'link', attrs: { href: 'https://example.com', title: 'x' } }))],
  ])('keeps %s', (_name, node) => {
    const before = doc(node, p(t('End')))
    expect(fromEditor(toEditor(before)!)).toEqual(before)
  })

  it('loses only empty lines at its end', () => {
    expect(fromEditor(toEditor(doc(p(t('a')), { type: 'paragraph' }))!)).toEqual(doc(p(t('a'))))
    expect(fromEditor(toEditor(null)!)).toBeNull()
  })

  it('is refused if the editor could not keep it', () => {
    expect(toEditor(doc({ type: 'bulletList', content: [p(t('not an item'))] }))).toBeNull()
    expect(toEditor(doc(t('text outside a paragraph')))).toBeNull()
  })
})

/** A state with the text from `from` to `to` selected. */
function select(content: Doc, from: number, to = from) {
  const state = EditorState.create({ doc: toEditor(content)! })
  return state.apply(state.tr.setSelection(TextSelection.create(state.doc, from, to)))
}
function run(state: EditorState, command: ReturnType<typeof setLink>) {
  let next = state
  expect(command(state, (tr) => (next = state.apply(tr)))).toBe(true)
  return next
}

it('changes, removes and inserts links', () => {
  const linked = doc(p(t('see '), t('this page', link('https://a.example')), t(' now')))
  const inside = select(linked, 7)
  expect(currentLink(inside)).toEqual({ href: 'https://a.example', from: 5, to: 14 })
  expect(fromEditor(run(inside, setLink('https://b.example')).doc)).toEqual(doc(p(t('see '), t('this page', link('https://b.example')), t(' now'))))
  expect(fromEditor(run(inside, setLink(null)).doc)).toEqual(doc(p(t('see this page now'))))
  expect(currentLink(select(linked, 2))).toBeUndefined()
  expect(fromEditor(run(select(doc(p(t('a '))), 3), setLink('https://b.example')).doc)).toEqual(doc(p(t('a '), t('https://b.example', link('https://b.example')))))
})

it('turns lists and quotes on, over and off', () => {
  const plain = doc(p(t('a')))
  const bullets = run(select(plain, 2), toggleList(schema.nodes.bulletList!))
  expect(fromEditor(bullets.doc)).toEqual(doc({ type: 'bulletList', content: [li(p(t('a')))] }))
  const numbers = run(bullets, toggleList(schema.nodes.orderedList!))
  expect(fromEditor(numbers.doc)).toEqual(doc({ type: 'orderedList', content: [li(p(t('a')))] }))
  expect(fromEditor(run(numbers, toggleList(schema.nodes.orderedList!)).doc)).toEqual(plain)
  expect(fromEditor(run(run(select(plain, 2), toggleQuote), toggleQuote).doc)).toEqual(plain)
})

it('puts a picture below the line, or above an empty one', () => {
  const put = (content: Doc, pos: number) => fromEditor(insertPicture(select(content, pos), pos, pictureNode(picture())).tr.doc)
  expect(put(doc(p(t('ab')), p(t('c'))), 2)).toEqual(doc(p(t('ab')), picture(), p(t('c'))))
  expect(put(doc(p(t('a')), { type: 'paragraph' }), 4)).toEqual(doc(p(t('a')), picture()))
  expect(put(doc({ type: 'bulletList', content: [li(p(t('a')))] }), 4)).toEqual(doc({ type: 'bulletList', content: [li(p(t('a')), picture())] }))
  expect(put(doc({ type: 'codeBlock', content: [t('a')] }), 1)).toEqual(doc({ type: 'codeBlock', content: [t('a')] }, picture()))
})

it('leaves the cursor where it was, with a line below the picture', () => {
  const { tr, at } = insertPicture(select(doc(p(t('ab'))), 2), 2, pictureNode(picture()))
  expect([at, tr.selection.from, tr.doc.childCount]).toEqual([4, 2, 3])
  expect(goBelow(EditorState.create({ doc: tr.doc }), at).selection.from).toBe(6)
})

it('changes only the description of a picture', () => {
  const state = select(doc(picture({ alt: 'Old', width: 20 }), p(t('a'))), 2)
  const saved = (alt: string) => fromEditor(state.tr.setNodeAttribute(0, 'alt', alt).doc)
  expect(saved('New')).toEqual(doc(picture({ alt: 'New', width: 20 }), p(t('a'))))
  expect(saved('')).toEqual(doc(picture({ width: 20 }), p(t('a'))))
})

it('completes addresses, and refuses what is not one', () => {
  expect(asAddress(' https://example.com/a ')).toBe('https://example.com/a')
  expect(asAddress('example.com/a?b')).toBe('https://example.com/a?b')
  expect(asAddress('ada@example.com')).toBe('mailto:ada@example.com')
  for (const wrong of ['', 'word', 'two words.com', 'javascript:alert(1.2)', '//example.com']) expect(asAddress(wrong), wrong).toBeUndefined()
})

it('counts text as the server does', () => {
  expect(textLength(doc(p(t('a😀')), { type: 'bulletList', content: [li(p(t('bc')))] }))).toBe(4)
})

it('knows when a name is being typed', () => {
  const typed = (text: string) => typedMention(select(doc(p(t(text))), text.length + 1))
  expect(typed('@')).toEqual({ query: '', from: 1, to: 2 })
  expect(typed('Ask (@Mei Tan')).toEqual({ query: 'Mei Tan', from: 6, to: 14 })
  for (const text of ['mei@example', '@ Mei', '@one two three four', 'Mei']) expect(typed(text), text).toBeUndefined()
  expect(typedMention(select(doc({ type: 'codeBlock', content: [t('@a')] }), 3))).toBeUndefined()
  expect(typedMention(select(doc(p(t('@a', { type: 'code' }))), 3))).toBeUndefined()
})
