// Turns a document into plain text with simple marks, such as **bold**, and
// back. The edit box uses it until there is a full editor.
import { isSafeLink, nodes, type Doc, type Mark, type Node } from './doc'

const markOrder = ['link', 'strong', 'em', 'strike', 'code']
const delimiters: Record<string, string> = { strong: '**', em: '*', strike: '~~' }
const address = /^https?:\/\/[^\s<>()[\]\\*`]*[^\s<>()[\]\\*`.,;:!?'"]/

// Text to document

export function parse(text: string): Doc {
  return { type: 'doc', version: 1, content: parseBlocks(text.replaceAll('\r\n', '\n').split('\n')) as unknown as Doc['content'] }
}

const heading = /^(#{1,6}) +(.+)$/
const bullet = /^([-*]) +(?=\S)/
const numbered = /^(\d{1,9})\. +(?=\S)/
const rule = /^---+$/
const fence = /^```([\w+#.-]*)$/
const startsBlock = (line: string) => heading.test(line) || bullet.test(line) || /^1\. +\S/.test(line) || rule.test(line) || fence.test(line) || line.startsWith('>')

function parseBlocks(lines: string[]): Node[] {
  const out: Node[] = []
  let i = 0
  while (i < lines.length) {
    const line = lines[i]!.trimEnd()
    let match: RegExpExecArray | null
    if (!line.trim()) i++
    else if ((match = fence.exec(line))) {
      let end = i + 1
      while (end < lines.length && lines[end]!.trimEnd() !== '```') end++
      const code = lines.slice(i + 1, end).join('\n')
      out.push({ type: 'codeBlock', ...(match[1] && { attrs: { language: match[1] } }), ...(code && { content: [{ type: 'text', text: code }] }) })
      i = end + 1
    } else if ((match = heading.exec(line))) {
      out.push({ type: 'heading', attrs: { level: match[1]!.length }, content: parseInline(match[2]!) })
      i++
    } else if (rule.test(line)) {
      out.push({ type: 'rule' })
      i++
    } else if (line.startsWith('>')) {
      const inner: string[] = []
      while (i < lines.length && lines[i]!.startsWith('>')) inner.push(lines[i++]!.replace(/^> ?/, ''))
      out.push({ type: 'blockquote', content: parseBlocks(inner) })
    } else if (bullet.test(line) || numbered.test(line)) {
      const marker = bullet.test(line) ? bullet : numbered
      const order = Number(numbered.exec(line)?.[1] ?? 1)
      const items: Node[] = []
      while (i < lines.length && (match = marker.exec(lines[i]!))) {
        const inner = [lines[i++]!.slice(match[0].length)]
        // What belongs to an item is indented as far as its text, or by two.
        while (i < lines.length && (/^ {2,}\S/.test(lines[i]!) || (!lines[i]!.trim() && /^ {2,}\S/.test(lines[i + 1] ?? '')))) {
          const indent = Math.min(match[0].length, lines[i]!.search(/\S|$/))
          inner.push(lines[i++]!.slice(indent))
        }
        items.push({ type: 'listItem', content: parseBlocks(inner) })
        if (!lines[i]?.trim() && marker.test(lines[i + 1] ?? '')) i++
      }
      out.push({ type: marker === bullet ? 'bulletList' : 'orderedList', ...(order !== 1 && { attrs: { order } }), content: items })
    } else {
      const content: Node[] = []
      do {
        if (content.length > 0) content.push({ type: 'hardBreak' })
        content.push(...parseInline(lines[i++]!.trim()))
      } while (i < lines.length && lines[i]!.trim() && !startsBlock(lines[i]!))
      out.push({ type: 'paragraph', content })
    }
  }
  return out
}

/** Where the text inside a pair of marks ends, or -1 if they don't close. */
function findClose(text: string, from: number, mark: string): number {
  for (let i = from; i < text.length; i++) {
    if (text[i] === '\\') i++
    else if (text[i] === '`' && text.includes('`', i + 1)) i = text.indexOf('`', i + 1)
    else if (mark === '*' && text.startsWith('**', i)) {
      const end = findClose(text, i + 2, '**')
      if (end < 0) return -1
      i = end + 1
    } else if (text.startsWith(mark, i) && i > from && !/\s/.test(text[i - 1]!)) {
      return mark === '**' && text[i + 2] === '*' ? i + 1 : i
    }
  }
  return -1
}

function parseLink(text: string, at: number) {
  let depth = 0
  for (let i = at; i < text.length; i++) {
    if (text[i] === '\\') i++
    else if (text[i] === '[') depth++
    else if (text[i] === ']' && --depth === 0) {
      if (text[i + 1] !== '(') return
      let open = 0
      for (let end = i + 1; end < text.length; end++) {
        if (/\s/.test(text[end]!)) return
        if (text[end] === '(') open++
        else if (text[end] === ')' && --open === 0) {
          const href = text.slice(i + 2, end)
          return i > at + 1 && isSafeLink(href) ? { label: text.slice(at + 1, i), href, end: end + 1 } : undefined
        }
      }
      return
    }
  }
}

function parseInline(text: string, marks: Mark[] = []): Node[] {
  const out: Node[] = []
  let plain = ''
  const flush = () => {
    if (plain) out.push({ type: 'text', text: plain, ...(marks.length > 0 && { marks }) })
    plain = ''
  }
  const linked = marks.some((m) => m.type === 'link')
  for (let i = 0; i < text.length; ) {
    if (text[i] === '\\' && /[!-/:-@[-`{-~]/.test(text[i + 1] ?? '')) {
      plain += text[i + 1]
      i += 2
      continue
    }
    const codeEnd = text[i] === '`' ? text.indexOf('`', i + 1) : -1
    if (codeEnd > i + 1) {
      flush()
      out.push({ type: 'text', text: text.slice(i + 1, codeEnd), marks: [...marks, { type: 'code' }] })
      i = codeEnd + 1
      continue
    }
    const pair = Object.entries(delimiters).find(([, d]) => text.startsWith(d, i))
    if (pair && /\S/.test(text[i + pair[1].length] ?? '') && !marks.some((m) => m.type === pair[0])) {
      const from = i + pair[1].length
      const end = findClose(text, from, pair[1])
      if (end > 0) {
        flush()
        out.push(...parseInline(text.slice(from, end), [...marks, { type: pair[0] }]))
        i = end + pair[1].length
        continue
      }
    }
    const link = text[i] === '[' && !linked ? parseLink(text, i) : undefined
    if (link) {
      flush()
      out.push(...parseInline(link.label, [...marks, { type: 'link', attrs: { href: link.href } }]))
      i = link.end
      continue
    }
    const bare = !linked && !/\w/.test(text[i - 1] ?? '') ? address.exec(text.slice(i))?.[0] : undefined
    if (bare) {
      flush()
      out.push({ type: 'text', text: bare, marks: [...marks, { type: 'link', attrs: { href: bare } }] })
      i += bare.length
      continue
    }
    plain += text[i++]
  }
  flush()
  return out
}

// Document to text

/** The document as text to edit, or null if that would lose something. */
export function toText(doc: Doc | null | undefined): string | null {
  if (!doc) return ''
  const text = printBlocks(nodes(doc)).join('\n')
  return same(parse(text), doc) ? text : null
}

function printBlocks(blocks: Node[]): string[] {
  const out: string[] = []
  blocks.forEach((block, i) => {
    if (i > 0) out.push('')
    out.push(...printBlock(block))
  })
  return out
}

function printBlock(node: Node): string[] {
  const content = node.content ?? []
  switch (node.type) {
    case 'paragraph':
      // A line that looks like the start of a list or heading isn't one here.
      return printInline(content).split('\n').map((line) => (startsBlock(line) || numbered.test(line) ? line.replace(/^(\d*)/, '$1\\') : line))
    case 'heading':
      return [`${'#'.repeat(Number(node.attrs?.level))} ${printInline(content)}`]
    case 'rule':
      return ['---']
    case 'blockquote':
      return printBlocks(content).map((line) => (line ? `> ${line}` : '>'))
    case 'codeBlock':
      return ['```' + String(node.attrs?.language ?? ''), ...(content.length > 0 ? content.map((n) => n.text ?? '').join('').split('\n') : []), '```']
    case 'bulletList':
    case 'orderedList':
      return content.flatMap((item, n) => {
        const marker = node.type === 'bulletList' ? '- ' : `${Number(node.attrs?.order ?? 1) + n}. `
        const [first = '', ...rest] = (item.content ?? []).flatMap((block, i) => (i > 0 && block.type === 'paragraph' ? ['', ...printBlock(block)] : printBlock(block)))
        return [marker + first, ...rest.map((line) => (line ? ' '.repeat(marker.length) + line : ''))]
      })
    default:
      return [] // toText notices that it is missing
  }
}

const has = (node: Node | undefined, mark: Mark) => node?.marks?.some((m) => canonical(m) === canonical(mark)) ?? false

function printInline(content: Node[]): string {
  let out = ''
  for (let i = 0; i < content.length; ) {
    const node = content[i]!
    if (node.type === 'hardBreak') {
      out += '\n'
      i++
      continue
    }
    const mark = [...(node.marks ?? [])].sort((a, b) => markOrder.indexOf(a.type) - markOrder.indexOf(b.type))[0]
    if (!mark) {
      out += (node.text ?? '').replace(/[\\*`[\]]|~(?=~)/g, '\\$&').replace(/(https?):(?=\/\/)/g, '$1\\:')
      i++
      continue
    }
    // Neighbors with the same mark share one pair of delimiters.
    const group: Node[] = []
    while (has(content[i], mark)) group.push(content[i++]!)
    const inner = group.map((n) => ({ ...n, marks: n.marks!.filter((m) => canonical(m) !== canonical(mark)) }))
    if (mark.type === 'code') out += group.map((n) => `\`${n.text ?? ''}\``).join('')
    else if (mark.type === 'link') {
      const href = String(mark.attrs?.href ?? '')
      const [only] = inner
      const alone = inner.length === 1 && only!.marks!.length === 0 && only!.text === href && address.exec(href)?.[0] === href
      out += alone && !/\w$/.test(out) && /^(?:\s|$)/.test(content[i]?.text ?? '') ? href : `[${printInline(inner)}](${href})`
    } else {
      const d = delimiters[mark.type] ?? ''
      out += d + printInline(inner) + d
    }
  }
  return out
}

// Comparing. It only hides differences that mean nothing: the order of marks
// and keys, text split into pieces, and values that are the default anyway.

function same(a: Doc, b: Doc): boolean {
  return canonical({ ...a, content: tidy(nodes(a)) }) === canonical({ ...b, content: tidy(nodes(b)) })
}

function tidy(content: Node[]): Node[] {
  const out: Node[] = []
  for (const node of content) {
    const { attrs, marks, content: inner, ...rest } = node
    const copy: Node = { ...rest }
    const isDefault = (node.type === 'orderedList' && canonical(attrs) === '{"order":1}') || (node.type === 'hardBreak' && canonical(attrs) === '{"text":"\\n"}')
    if (attrs && Object.keys(attrs).length > 0 && !isDefault) copy.attrs = attrs
    if (marks && marks.length > 0) copy.marks = [...marks].sort((a, b) => markOrder.indexOf(a.type) - markOrder.indexOf(b.type))
    if (inner && inner.length > 0) copy.content = tidy(inner)
    const last = out.at(-1)
    if (copy.type === 'text' && last?.type === 'text' && canonical({ ...last, text: '' }) === canonical({ ...copy, text: '' })) last.text = `${last.text}${copy.text}`
    else out.push(copy)
  }
  return out
}

/** JSON with sorted keys, so that equal values give equal text. */
function canonical(value: unknown): string {
  return JSON.stringify(value, (_key, v: unknown) =>
    v && typeof v === 'object' && !Array.isArray(v) ? Object.fromEntries(Object.entries(v).sort(([a], [b]) => (a < b ? -1 : 1))) : v,
  )
}
