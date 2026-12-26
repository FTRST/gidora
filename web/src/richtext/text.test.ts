import { describe, expect, it } from 'vitest'
import type { Doc, Node } from './doc'
import { parse, toText } from './text'

const doc = (...content: Node[]) => ({ type: 'doc', version: 1, content }) as unknown as Doc
const p = (...content: Node[]): Node => ({ type: 'paragraph', content })
const t = (text: string, ...marks: string[]): Node => ({ type: 'text', text, ...(marks.length > 0 && { marks: marks.map((type) => ({ type })) }) })
const a = (text: string, href: string): Node => ({ type: 'text', text, marks: [{ type: 'link', attrs: { href } }] })
const li = (...content: Node[]): Node => ({ type: 'listItem', content })

describe('text to document and back', () => {
  it.each<[string, string, Node[]]>([
    ['paragraphs and line breaks', 'One\nTwo\n\nThree', [p(t('One'), { type: 'hardBreak' }, t('Two')), p(t('Three'))]],
    ['marks', '**b** *i* ~~s~~ `c*d`', [p(t('b', 'strong'), t(' '), t('i', 'em'), t(' '), t('s', 'strike'), t(' '), t('c*d', 'code'))]],
    ['marks inside marks', '**a *b***', [p(t('a ', 'strong'), t('b', 'strong', 'em'))]],
    ['links', '[Site](https://example.com/a_(b)) https://example.com/x', [p(a('Site', 'https://example.com/a_(b)'), t(' '), a('https://example.com/x', 'https://example.com/x'))]],
    ['headings and dividers', '## Two\n\n---', [{ type: 'heading', attrs: { level: 2 }, content: [t('Two')] }, { type: 'rule' }]],
    ['code', '```go\na := *b\n\n# c\n```', [{ type: 'codeBlock', attrs: { language: 'go' }, content: [t('a := *b\n\n# c')] }]],
    ['quotes', '> One\n>\n> Two', [{ type: 'blockquote', content: [p(t('One')), p(t('Two'))] }]],
    ['lists', '- One\n  - Inner\n- Two', [{ type: 'bulletList', content: [li(p(t('One')), { type: 'bulletList', content: [li(p(t('Inner')))] }), li(p(t('Two')))] }]],
    ['numbered lists', '3. Three\n4. Four', [{ type: 'orderedList', attrs: { order: 3 }, content: [li(p(t('Three'))), li(p(t('Four')))] }]],
    ['Hebrew', 'שלום **עולם**', [p(t('שלום '), t('עולם', 'strong'))]],
  ])('%s', (_name, text, content) => {
    expect(parse(text)).toEqual(doc(...content))
    expect(toText(doc(...content))).toBe(text)
  })

  it.each(['2 * 3 * 4 = 24', 'snake_case_name', '- not a list', '# not a heading', '2026. A year', '> 5', '```', '---', '[x](y)', 'a \\ b', '~~', '**', 'http://example.com'])('keeps the plain text %s', (text) => {
    const plain = doc(p(t(text)))
    const printed = toText(plain)
    expect(printed).not.toBeNull()
    expect(parse(printed!)).toEqual(plain)
  })

  it('leaves marks that make no sense as they are', () => {
    expect(parse('2 * 3 ** 4 `5 [6] ~~7')).toEqual(doc(p(t('2 * 3 ** 4 `5 [6] ~~7'))))
  })

  it('never makes a link that runs a script', () => {
    expect(JSON.stringify(parse('[x](javascript:alert(1)) [y](//example.com)'))).not.toContain('link')
  })

  it('ignores differences without a meaning', () => {
    expect(toText(doc({ type: 'orderedList', attrs: { order: 1 }, content: [li(p(t('a'), t('b')))] }))).toBe('1. ab')
    expect(toText(doc(p(t('x', 'em', 'strong'))))).toBe('***x***')
    expect(toText(null)).toBe('')
  })

  it.each<[string, Node]>([
    ['a table', { type: 'table', content: [] }],
    ['an unknown mark', p(t('x', 'underline'))],
    ['an unknown attribute', { type: 'paragraph', attrs: { localId: '1' }, content: [t('x')] }],
    ['a mention', p({ type: 'mention', attrs: { id: '1', text: '@Ada' } })],
    ['two lists in a row', { type: 'blockquote', content: [{ type: 'bulletList', content: [li(p(t('a')))] }, { type: 'bulletList', content: [li(p(t('b')))] }] }],
  ])('does not offer to edit %s, which would be lost', (_name, node) => {
    expect(toText(doc(p(t('Before')), node))).toBeNull()
  })
})
