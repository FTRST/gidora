// Finds the place in an unfinished query where someone is typing. It only
// decides what to suggest, so it gives up where it doesn't understand the text.
// The server's parser is the only judge of a query.

export type Place = {
  kind: 'field' | 'operator' | 'value' | 'group' | 'linked' | 'project' | 'join' | 'sort' | 'direction'
  /** What was typed of the thing so far, without its quote. */
  typed: string
  /** The text that a suggestion replaces. */
  from: number
  to: number
  /** The text starts with a quote. */
  quoted: boolean
  /** As written, without quotes, for an operator, a value or a direction. */
  field: string
  /** In lower case, for a value. */
  operator: string
  /** For a value: before the ( of a list or inside it. */
  list?: 'before' | 'inside'
  /** For a join: outside all parentheses, where the sorting can start. */
  top: boolean
  /** Nothing was written before it. */
  first: boolean
}

type Token = { text: string; from: number; to: number; kind: 'word' | 'quoted' | 'open' | 'symbol' }

const pattern = /(["'])((?:\\[^]|(?!\1)[^\\])*)(\1|\\?$)|&&|\|\||!=|!~|>=|<=|[()!,=~<>&|\\]|[^\s()!,=~<>&|"'\\]+/g
export const unescape = (text: string) => text.replace(/\\([^])/g, '$1')

function tokens(text: string): Token[] {
  return Array.from(text.matchAll(pattern), (m) => {
    const place = { from: m.index, to: m.index + m[0].length }
    if (m[1]) return { ...place, text: unescape(m[2]!), kind: m[3] === m[1] ? 'quoted' : 'open' }
    return { ...place, text: m[0], kind: /^[()!,=~<>&|\\]/.test(m[0]) ? 'symbol' : 'word' }
  })
}

const comparisons = ['=', '!=', '~', '!~', '<', '<=', '>', '>=']
const syntax = ['and', 'or', 'not', 'order', 'by', 'asc', 'desc', 'in', 'is', 'was', 'changed']

const versionFunctions = ['releasedversions', 'unreleasedversions', 'latestreleasedversion', 'earliestunreleasedversion']

type State = 'field' | 'operator' | 'not' | 'is' | 'is not' | 'value' | 'list' | 'values' | 'after value' | 'call' | 'join' | 'order' | 'sort' | 'direction' | 'sorted' | 'group' | 'after group' | 'linked' | 'after linked' | 'description' | 'project'

export function scan(text: string, caret: number): Place | undefined {
  const all = tokens(text)
  // A word that touches the caret is still being typed. So is a quote without its end.
  const at = all.findIndex((t) => t.from < caret && (t.kind === 'word' || t.kind === 'open' ? caret <= t.to : caret < t.to))
  const current = all[at]
  const before = all.filter((t) => t.to <= caret && t !== current)
  const after = all.find((t) => t.from >= caret && t !== current)
  if (current?.kind === 'symbol' || (!current && after?.from === caret && after.text !== ')')) return
  // Something directly behind a finished quote or ) would run into it.
  const last = before.at(-1)
  const touching = !current && last?.to === caret && (last.kind === 'quoted' || last.text === ')')

  let state = 'field' as State
  let back: State = 'join'
  let depth = 0
  let field = ''
  let operator = ''
  // Where the words of an operator or of ORDER BY start.
  let start = 0
  for (const [i, t] of before.entries()) {
    const word = t.kind === 'word' ? t.text.toLowerCase() : ''
    const symbol = t.kind === 'symbol' ? t.text : ''
    const literal = t.kind === 'quoted' || (!!word && !syntax.includes(word))
    const called = !!word && all[i + 1]?.text === '(' && all[i + 1]!.kind === 'symbol'
    function value(next: State): State | undefined {
      if (called) {
        back = next
        return 'call'
      }
      return literal ? next : undefined
    }
    function next(): State | undefined {
      switch (state) {
        case 'field':
          if (word === 'not' || symbol === '!') return 'field'
          if (symbol === '(') {
            depth++
            return 'field'
          }
          if (word === 'order' && i === 0) {
            start = t.from
            return 'order'
          }
          if (symbol || called) return
          field = t.text
          return 'operator'
        case 'operator':
          start = t.from
          operator = symbol || word
          if (comparisons.includes(symbol)) return 'value'
          return word === 'in' ? 'list' : word === 'not' ? 'not' : word === 'is' ? 'is' : undefined
        case 'not':
          operator = 'not in'
          return word === 'in' ? 'list' : undefined
        case 'is':
          if (word === 'not') {
            operator = 'is not'
            return 'is not'
          }
          return word === 'empty' || word === 'null' ? 'join' : undefined
        case 'is not': return word === 'empty' || word === 'null' ? 'join' : undefined
        case 'value': return value('join')
        case 'list': return symbol === '(' ? 'values' : called ? value('join') : undefined
        case 'values': return value('after value')
        case 'after value': return symbol === ',' ? 'values' : symbol === ')' ? 'join' : undefined
        case 'call': {
          const name = before[i - 1]!.text.toLowerCase()
          return name === 'membersof' ? 'group' : name === 'linkedissues' ? 'linked' : versionFunctions.includes(name) ? 'project' : 'after group'
        }
        case 'group':
        case 'description': return literal ? 'after group' : undefined
        // Some of them also work without a project.
        case 'project': return literal ? 'after group' : symbol === ')' ? back : undefined
        case 'linked': return literal ? 'after linked' : undefined
        case 'after linked': return symbol === ',' ? 'description' : symbol === ')' ? back : undefined
        case 'after group': return symbol === ')' ? back : undefined
        case 'join':
          if (['and', 'or'].includes(word) || symbol === '&&' || symbol === '||') return 'field'
          if (symbol === ')' && depth) {
            depth--
            return 'join'
          }
          start = t.from
          return word === 'order' && !depth ? 'order' : undefined
        case 'order': return word === 'by' ? 'sort' : undefined
        case 'sort':
          field = t.text
          return symbol ? undefined : 'direction'
        case 'direction':
          if (word === 'asc' || word === 'desc') return 'sorted'
          return symbol === ',' ? 'sort' : undefined
        case 'sorted': return symbol === ',' ? 'sort' : undefined
      }
    }
    const result = next()
    if (!result) return
    state = result
  }
  if (touching) return

  const place = {
    typed: '', from: caret, to: caret, quoted: false, field, operator, top: depth === 0, first: !before.length,
  }
  if (current) {
    place.quoted = current.kind !== 'word'
    place.from = current.from
    // Without its end, a quote would swallow the rest of the query.
    place.to = current.kind === 'open' ? caret : current.to
    const written = text.slice(current.from, caret)
    place.typed = place.quoted ? unescape(written.slice(1)) : written
  }
  const kinds: Partial<Record<State, Place['kind']>> = {
    field: 'field', operator: 'operator', not: 'operator', is: 'value', 'is not': 'value', value: 'value', list: 'value',
    values: 'value', join: 'join', order: 'join', sort: 'sort', direction: 'direction', group: 'group', linked: 'linked', project: 'project',
  }
  const kind = kinds[state]
  if (!kind) return
  if (state === 'not' || state === 'order') {
    // Both words are one suggestion.
    place.typed = text.slice(start, caret).replace(/\s+/g, ' ')
    place.from = start
  }
  if (place.quoted && ['operator', 'join', 'direction'].includes(kind)) return
  // A suggestion must fit before what follows.
  if (after) {
    const next = after.kind === 'quoted' || after.kind === 'open' ? '' : after.text.toLowerCase()
    const joins = ['and', 'or', '&&', '||', 'order']
    const fits: Record<Place['kind'], boolean> = {
      field: [...comparisons, 'in', 'is', 'not'].includes(next),
      operator: false,
      value: state === 'values' ? [',', ')'].includes(next) : [...joins, ')'].includes(next),
      group: next === ')',
      linked: next === ')',
      project: next === ')',
      join: ![...joins, 'by'].includes(next),
      sort: ['asc', 'desc', ','].includes(next),
      direction: next === ',',
    }
    if (!fits[kind]) return
  }
  return { ...place, kind, ...(state === 'list' && { list: 'before' as const }), ...(state === 'values' && { list: 'inside' as const }) }
}
