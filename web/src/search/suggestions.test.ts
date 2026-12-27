import { expect, test } from 'vitest'
import { seed } from '../../mock/data'
import { parse } from '../../mock/jql'
import { reference } from '../../mock/suggestions'
import { scan } from './scan'
import { asks, insert, readReference, suggest, valueOption, type Option } from './suggestions'

const option = (id: string, value: string) => ({ id, value, disabled: false, context: '10002' })
function start(me = 'user-ada') {
  const state = seed()
  state.me = me
  for (const [i, [name, kind]] of ([['Tech lead', 'userpicker'], ['Colour', 'select'], ['Order', 'float'], ['Notes', 'textarea'], ['Due', 'datepicker'], ['Launch', 'datetime']] as const).entries()) {
    const context = String(10001 + i)
    state.fields.push({ id: 'customfield_' + context, context, name, kind, description: '', trashed: false,
      contexts: [{ id: context, projects: null, types: [], value: '' }], options: kind === 'select' ? [option('10001', 'Red')] : [] })
  }
  return { state, data: readReference(reference(state)) }
}
const text = (o: Option) => o.label.map((l) => l.text).join('')
function at(query: string, data = start().data) {
  const place = scan(query, query.length)
  return place ? suggest(place, data).map(text) : []
}

test('suggests what fits in each place', () => {
  expect(at('sta')).toEqual(['status', 'statusCategory'])
  expect(at('ead')).toEqual(['Tech lead'])
  expect(at('10005')).toEqual(['cf[10005]'])
  expect(at('due')).toEqual(['due', 'duedate', 'cf[10005]'])
  expect(at('')).toContain('ORDER BY')
  expect(at('a = 1 AND ')).toContain('NOT')
  expect(at('a = 1 AND ')).not.toContain('ORDER BY')
  expect(at('summary ')).toEqual(['~', '!~'])
  expect(at('"tech lead" i')).toEqual(['IN', 'IS', 'IS NOT'])
  expect(at('cf[10001] not')).toEqual(['NOT IN'])
  expect(at('status not i')).toEqual(['NOT IN'])
  expect(at('attachments is ')).toEqual(['EMPTY', 'NOT EMPTY'])
  expect(at('attachments is n')).toEqual(['NOT EMPTY'])
  expect(at('assignee = ')).toEqual(['currentUser()', 'EMPTY'])
  expect(at('assignee in ')).toEqual(['currentUser()', 'membersOf()'])
  expect(at('assignee in (')).toEqual(['currentUser()'])
  expect(at('issue in ')).toEqual(['linkedIssues()'])
  expect(at('issue in (')).toEqual([])
  expect(at('sprint = ')).toEqual(['EMPTY'])
  expect(at('sprint in (a, ')).toEqual(['openSprints()', 'closedSprints()', 'futureSprints()'])
  expect(at('fixVersion = ')).toEqual(['latestReleasedVersion()', 'earliestUnreleasedVersion()', 'EMPTY'])
  expect(at('fixVersion in ')).toEqual(['releasedVersions()', 'unreleasedVersions()', 'latestReleasedVersion()', 'earliestUnreleasedVersion()'])
  expect(at('affectedVersion in (1.0, unr')).toEqual(['unreleasedVersions()', 'earliestUnreleasedVersion()'])
  expect(at('project = 1 ')).toEqual(['AND', 'OR', 'ORDER BY'])
  expect(at('(project = 1 ')).toEqual(['AND', 'OR'])
  expect(at('ORDER BY no')).toEqual([])
  expect(at('ORDER BY created ')).toEqual(['ASC', 'DESC'])
  expect(at('nothing ')).toEqual([])
  expect(at('summary = ')).toEqual([])
  expect(at('assignee in ', start('user-mei').data)).toEqual(['currentUser()'])
})

// Every suggestion that finishes a comparison, a list or the sorting is given to
// the parser, and from every other one the next suggestions are tried.
test('everything it inserts can be parsed', () => {
  const { state, data } = start()
  const values: Record<string, string> = { project: 'DEMO', issuetype: 'Bug', status: 'In Progress', priority: 'Low', user: 'Mei Tanaka', option: 'Red' }
  let parsed = 0
  function check(query: string, depth: number) {
    const place = scan(query, query.length)
    if (place?.kind === 'join' || (query.includes('ORDER BY') && place?.kind !== 'sort')) {
      expect(() => parse(query, state, false), query).not.toThrow()
      parsed++
      return
    }
    if (!place || depth > 6) throw new Error('stuck at ' + query)
    const options = suggest(place, data).filter((o) => !['NOT', 'ORDER BY'].includes(text(o)))
    if (place.kind === 'group') options.push(valueOption(place, data, 'Customer support'))
    if (place.kind === 'project') options.push(valueOption(place, data, 'DEMO'))
    if (place.kind === 'linked') options.push(valueOption(place, data, 'DEMO-1'))
    if (place.kind === 'value' && !place.operator.startsWith('is')) {
      const type = data.fields.find((f) => f.name.toLowerCase() === place.field.toLowerCase() || f.id === place.field)!.types[0]!
      options.push(valueOption(place, data, values[type] ?? (type.startsWith('date') ? '2027-01-31' : '5')))
    }
    for (const o of options) {
      const next = insert(query, place, o)
      expect(next.caret).toBe(next.query.length)
      const listed = place.kind === 'project' ? / in \(/i.test(next.query) : place.list && !/(\(|(Sprints|eleasedVersions)\(\) )$/.test(next.query)
      check(listed ? next.query + ') ' : next.query, depth + 1)
    }
  }
  check('', 0)
  check('ORDER BY ', 0)
  expect(parsed).toBeGreaterThan(250)
})

test('a value is written so that it stays one value', () => {
  const { data, state } = start()
  const put = (query: string, value: string, caret = query.length) => {
    const place = scan(query, caret)!
    return insert(query, place, valueOption(place, data, value)).query
  }
  expect(put('project = de', 'DEMO')).toBe('project = DEMO ')
  expect(put('project=de', 'DEMO')).toBe('project= DEMO ')
  expect(put('project = "de', 'DEMO')).toBe('project = "DEMO" ')
  expect(put('status in ', 'To Do')).toBe('status in ("To Do"')
  expect(put('status in (Done,', 'To Do')).toBe('status in (Done, "To Do"')
  expect(put('status in (d) AND a = 1', 'Done', 12)).toBe('status in (Done) AND a = 1')
  expect(put('status = d  AND a = 1', 'Done', 10)).toBe('status = Done AND a = 1')
  expect(put('assignee in membersOf(', 'Day team')).toBe('assignee in membersOf("Day team") ')
  expect(put('assignee in membersOf(d)', 'Day team', 23)).toBe('assignee in membersOf("Day team")')
  expect(put('fixVersion = latestReleasedVersion(', 'DEMO')).toBe('fixVersion = latestReleasedVersion(DEMO) ')
  expect(put('fixVersion in releasedVersions(d)', 'DEMO', 32)).toBe('fixVersion in releasedVersions(DEMO)')
  expect(put('issue in linkedIssues(', 'DEMO-1')).toBe('issue in linkedIssues(DEMO-1) ')
  expect(put('issue in linkedIssues(d)', 'DEMO-1', 23)).toBe('issue in linkedIssues(DEMO-1)')
  for (const value of ['Order', 'EMPTY', 'a"b\\', "it's", 'x) OR (y', '100%', '{', 'currentUser()', 'שלום', '-1', '😀', '=', ' ']) {
    expect(parse(put('labels = ', value), state).where, value).toMatchObject({ operand: { value } })
  }
})

test('names from the server are text and not HTML', () => {
  const { data } = start()
  const place = scan('key = f', 7)!
  expect(valueOption(place, data, 'DEMO-1', 'DEMO-1 <b>F</b>ix &lt;img src=x&gt; &amp; &#34;more&#34;')).toEqual({
    insert: 'DEMO-1 ', label: [{ text: 'DEMO-1 ', bold: false }, { text: 'F', bold: true }, { text: 'ix <img src=x> & "more"', bold: false }],
  })
})

test('asks the server only where it has values', () => {
  const asked = (query: string, data = start().data) => asks(scan(query, query.length)!, data)
  expect(['status = ', 'cf[10002] in (', '"tech lead" != m', 'assignee in membersOf('].map((q) => asked(q))).toEqual([true, true, true, true])
  expect(['summary ~ ', 'due > ', 'priority is ', 'status ~ ', 'nothing = ', 'status', 'labels = "' + 'x'.repeat(256), 'status in membersOf('].map((q) => asked(q))).toEqual(Array(8).fill(false))
  expect(asked('assignee in membersOf(', start('user-mei').data)).toBe(false)
  expect(asked('fixVersion = latestReleasedVersion(')).toBe(true)
  expect(['issue in linkedIssues(', 'status in linkedIssues('].map((q) => asked(q))).toEqual([true, false])
})
