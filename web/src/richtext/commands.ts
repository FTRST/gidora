import { baseKeymap, chainCommands, exitCode, setBlockType, toggleMark, wrapIn } from 'prosemirror-commands'
import { history, redo, undo } from 'prosemirror-history'
import { InputRule, inputRules, textblockTypeInputRule, undoInputRule, wrappingInputRule } from 'prosemirror-inputrules'
import { keymap } from 'prosemirror-keymap'
import type { MarkType, Node as EditorNode, NodeType } from 'prosemirror-model'
import { liftListItem, sinkListItem, splitListItem, wrapInList } from 'prosemirror-schema-list'
import { TextSelection, type Command, type EditorState } from 'prosemirror-state'
import { liftTarget } from 'prosemirror-transform'
import { isSafeLink } from './doc'
import { schema } from './schema'

const { nodes: n, marks: m } = schema
export const indent = sinkListItem(n.listItem!)
export const outdent = liftListItem(n.listItem!)

/** The closest of these around the cursor, with its depth. */
export function around(state: EditorState, ...types: NodeType[]) {
  const { $from } = state.selection
  for (let depth = $from.depth; depth > 0; depth--) if (types.includes($from.node(depth).type)) return { node: $from.node(depth), pos: $from.before(depth), depth }
}
export const inCode = (state: EditorState) => !!state.selection.$from.parent.type.spec.code

export function hasMark(state: EditorState, type: MarkType) {
  const { empty, from, to, $from } = state.selection
  return empty ? !!type.isInSet(state.storedMarks ?? $from.marks()) : state.doc.rangeHasMark(from, to, type)
}

export function toggleList(type: NodeType): Command {
  return (state, dispatch) => {
    const list = around(state, n.bulletList!, n.orderedList!)
    if (!list) return wrapInList(type)(state, dispatch)
    if (list.node.type === type) return outdent(state, dispatch)
    dispatch?.(state.tr.setNodeMarkup(list.pos, type, { extra: list.node.attrs.extra }))
    return true
  }
}

export const toggleQuote: Command = (state, dispatch) => {
  const { $from, $to } = state.selection
  if (!around(state, n.blockquote!)) return wrapIn(n.blockquote!)(state, dispatch)
  const range = $from.blockRange($to, (node) => node.type === n.blockquote)
  const target = range && liftTarget(range)
  if (!range || target == null) return false
  dispatch?.(state.tr.lift(range, target))
  return true
}

/** The styles of a line, as the style list names them. */
export const setStyle = (style: string): Command => {
  if (style === 'code') return setBlockType(n.codeBlock!)
  return style === 'text' ? setBlockType(n.paragraph!) : setBlockType(n.heading!, { level: Number(style) })
}
export function currentStyle(state: EditorState): string {
  const { type, attrs } = state.selection.$from.parent
  return type === n.codeBlock ? 'code' : type === n.heading ? String(attrs.level) : 'text'
}

/** The link at the cursor and all the text it covers. */
export function currentLink(state: EditorState) {
  const { $from, from, to } = state.selection
  const at = $from.parent.childAfter($from.parentOffset)
  const before = $from.parent.childBefore($from.parentOffset)
  const link = m.link!.isInSet(at.node?.marks ?? []) ?? (from === to ? m.link!.isInSet(before.node?.marks ?? []) : undefined)
  if (!link) return
  let start = $from.start()
  let end = start
  let pos = start
  for (const child of $from.parent.children) {
    if (!link.isInSet(child.marks)) {
      if (pos >= from) break
      start = pos + child.nodeSize
    }
    pos += child.nodeSize
    end = pos
  }
  return { href: String(link.attrs.href), from: start, to: end }
}

/** Links the selected text, the link at the cursor, or the address itself. */
export const setLink = (href: string | null): Command => (state, dispatch) => {
  const link = currentLink(state)
  const { from, to, empty } = state.selection
  const mark = href === null ? undefined : m.link!.create({ href })
  const range = empty ? link : { from, to }
  const tr = state.tr
  if (range) {
    tr.removeMark(range.from, range.to, m.link)
    if (mark) tr.addMark(range.from, range.to, mark)
  } else if (mark) tr.replaceSelectionWith(schema.text(href!, [mark]), false)
  dispatch?.(tr.scrollIntoView())
  return true
}

/** Puts a picture below the line at `pos`, or in the place of an empty one. What
 * is selected stays selected. */
export function insertPicture(state: EditorState, pos: number, picture: EditorNode) {
  const $pos = state.doc.resolve(pos)
  let at = pos
  if ($pos.parent.type === n.paragraph && !$pos.parent.content.size) at = $pos.before()
  else for (let depth = $pos.depth; depth > 0 && !$pos.node(depth).canReplaceWith($pos.indexAfter(depth), $pos.indexAfter(depth), picture.type); depth--) at = $pos.after(depth)
  const tr = state.tr.insert(at, picture)
  // A line to go on writing. It isn't saved if it stays empty.
  if (tr.doc.lastChild!.type === picture.type) tr.insert(tr.doc.content.size, n.paragraph!.create())
  return { tr, at }
}

/** Puts the cursor at the end of the line below the block at `pos`, with a new one
 * if needed. */
export function goBelow(state: EditorState, pos: number) {
  const { tr } = state
  const after = pos + state.doc.nodeAt(pos)!.nodeSize
  if (!state.doc.nodeAt(after)?.isTextblock) tr.insert(after, n.paragraph!.create())
  return tr.setSelection(TextSelection.create(tr.doc, after + 1 + tr.doc.nodeAt(after)!.content.size)).scrollIntoView()
}

/** The name that is being typed after an @, and where that starts. */
export function typedMention(state: EditorState) {
  const { $from, empty, from } = state.selection
  if (!empty || inCode(state) || hasMark(state, m.code!)) return
  const text = $from.parent.textBetween(Math.max(0, $from.parentOffset - 80), $from.parentOffset, undefined, '\ufffc')
  const match = /(?:^|[\s(\[{"'«“„/\ufffc])@((?:[^\s@\ufffc]+(?: [^\s@\ufffc]+){0,2} ?)?)$/.exec(text)
  if (match) return { query: match[1]!, from: from - match[1]!.length - 1, to: from }
}

/** Starts a mention, as typing @ does. */
export const startMention: Command = (state, dispatch) => {
  if (inCode(state)) return false
  const { $from, from } = state.selection
  const before = $from.parent.textBetween(0, $from.parentOffset, undefined, ' ')
  dispatch?.(state.tr.insertText(before && !/\s$/.test(before) ? ' @' : '@', from).scrollIntoView())
  return true
}

/** Completes what a person typed as an address. Undefined if it isn't one. */
export function asAddress(typed: string): string | undefined {
  const text = typed.trim()
  if (!text || /\s/.test(text)) return
  if (isSafeLink(text)) return text
  if (/^[^@:/]+@[^@:/]+\.[^@:/]+$/.test(text)) return `mailto:${text}`
  if (/^[^:/?#@]+\.[^:/?#@.]+(?:[:/?#].*)?$/.test(text)) return `https://${text}`
}

// Two empty lines at the end of code go on below it. Phones have no other way.
const leaveCode: Command = (state, dispatch) => {
  const { $from, empty } = state.selection
  if (!empty || !inCode(state) || $from.parentOffset < $from.parent.content.size || !$from.parent.textContent.endsWith('\n')) return false
  if (!exitCode(state)) return false
  if (dispatch) {
    const after = $from.after()
    const tr = state.tr.insert(after, n.paragraph!.create())
    tr.setSelection(TextSelection.create(tr.doc, after + 1)).delete($from.pos - 1, $from.pos)
    dispatch(tr.scrollIntoView())
  }
  return true
}
const lineBreak: Command = (state, dispatch) => {
  if (inCode(state)) return false
  dispatch?.(state.tr.replaceSelectionWith(n.hardBreak!.create()).scrollIntoView())
  return true
}

/** Turns text between marks, such as **bold**, into marked text. */
function marked(delimiter: string, type: MarkType) {
  const [c] = delimiter
  const d = delimiter.replaceAll('*', '\\*')
  return new InputRule(new RegExp(`(?:^|[^${c}\\w])(${d}[^\\s${c}](?:[^${c}]*[^\\s${c}])?${d})$`), (state, match, start, end) => {
    const from = start + match[0].length - match[1]!.length
    const tr = state.tr.addMark(from, end, type.create())
    if (delimiter.length > 1) tr.delete(end - delimiter.length + 1, end)
    return tr.delete(from, from + delimiter.length).removeStoredMark(type)
  })
}

const rules = inputRules({
  rules: [
    textblockTypeInputRule(/^(#{1,6})\s$/, n.heading!, (match) => ({ level: match[1]!.length })),
    textblockTypeInputRule(/^```$/, n.codeBlock!),
    wrappingInputRule(/^\s*[-*]\s$/, n.bulletList!),
    wrappingInputRule(/^(\d{1,9})\.\s$/, n.orderedList!, (match) => ({ order: match[1] === '1' ? null : Number(match[1]) }), (match, node) => node.childCount + Number(node.attrs.order ?? 1) === Number(match[1])),
    wrappingInputRule(/^\s*>\s$/, n.blockquote!),
    new InputRule(/^---$/, (state, _match, start, end) => {
      const line = state.doc.resolve(start)
      if (line.parent.type !== n.paragraph || end !== line.end()) return null
      const tr = state.tr.replaceWith(line.before(), line.after(), [n.rule!.create(), n.paragraph!.create()])
      return tr.setSelection(TextSelection.create(tr.doc, line.before() + 2))
    }),
    marked('**', m.strong!),
    marked('*', m.em!),
    marked('~~', m.strike!),
    marked('`', m.code!),
    // An address becomes a link when the word after it starts.
    new InputRule(/(?:^|\s)(https?:\/\/[^\s<>]*[^\s<>.,;:!?'")\]])[.,;:!?'")\]]*\s$/, (state, match, start, end) => {
      const from = start + match[0].indexOf(match[1]!)
      if (state.doc.rangeHasMark(from, end, m.link!)) return null
      return state.tr.addMark(from, from + match[1]!.length, m.link!.create({ href: match[1] })).insertText(' ', end)
    }),
  ],
})

export const plugins = [
  rules,
  history(),
  keymap({
    'Mod-z': undo,
    'Shift-Mod-z': redo,
    'Mod-y': redo,
    'Mod-b': toggleMark(m.strong!),
    'Mod-i': toggleMark(m.em!),
    'Mod-e': toggleMark(m.code!),
    'Mod-]': indent,
    'Mod-[': outdent,
    Backspace: undoInputRule,
    'Shift-Enter': lineBreak,
    Enter: chainCommands(leaveCode, splitListItem(n.listItem!)),
  }),
  keymap(baseKeymap),
]
