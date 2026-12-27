import { expect, test } from 'vitest'
import { scan } from './scan'

// The last | stands for the caret.
const at = (query: string) => {
  const caret = query.lastIndexOf('|')
  return scan(query.slice(0, caret) + query.slice(caret + 1), caret)
}

test.each([
  // [query, what is expected there, what was typed]
  ['|', 'field', ''],
  ['  |', 'field', ''],
  ['sta|', 'field', 'sta'],
  ['sta|tus = Done', 'field', 'sta'],
  ['"Tech le|', 'field', 'Tech le'],
  ["'Tech le|", 'field', 'Tech le'],
  ['NOT |', 'field', ''],
  ['! (|', 'field', ''],
  ['a = 1 AND |', 'field', ''],
  ['a = 1 || ((b|', 'field', 'b'],
  ['status |', 'operator', ''],
  ['status i|', 'operator', 'i'],
  ['"Tech lead" |', 'operator', ''],
  ['status not |', 'operator', 'not '],
  ['status not  i|', 'operator', 'not i'],
  ['status =|', 'value', ''],
  ['status = Do|', 'value', 'Do'],
  ['status = "In Pr|', 'value', 'In Pr'],
  ['status = "In Pr|ogress"', 'value', 'In Pr'],
  ['status = "a \\"b|', 'value', 'a "b'],
  ['status = "a\\|', 'value', 'a\\'],
  ['due is |', 'value', ''],
  ['due is not e|', 'value', 'e'],
  ['status in |', 'value', ''],
  ['status in (|', 'value', ''],
  ['status in (|)', 'value', ''],
  ['status not in (Done, "To |', 'value', 'To '],
  ['a = currentUser() |', 'join', ''],
  ['a in (currentUser(), |', 'value', ''],
  ['a in membersOf(|', 'group', ''],
  ['a in membersOf("Day t|")', 'group', 'Day t'],
  ['a in membersOf(x) |', 'join', ''],
  ['a in linkedIssues(DEMO|', 'linked', 'DEMO'],
  ['a = latestReleasedVersion(DE|', 'project', 'DE'],
  ['a in releasedVersions(|)', 'project', ''],
  ['a in releasedVersions() |', 'join', ''],
  ['a in (earliestUnreleasedVersion(DEMO), |', 'value', ''],
  ['a in linkedIssues(|)', 'linked', ''],
  ['a in linkedIssues(DEMO-1) |', 'join', ''],
  ['a not in linkedIssues(DEMO-1, "is blocked by") |', 'join', ''],
  ['status = Done |', 'join', ''],
  ['status = Done a|', 'join', 'a'],
  ['status in (Done) |', 'join', ''],
  ['due is empty |', 'join', ''],
  ['(status = Done) |', 'join', ''],
  ['status = Done order |', 'join', 'order '],
  ['order b|', 'join', 'order b'],
  ['ORDER BY |', 'sort', ''],
  ['a = 1 order by cre|', 'sort', 'cre'],
  ['ORDER BY a DESC, |', 'sort', ''],
  ['ORDER BY created |', 'direction', ''],
  ['ORDER BY a, created d|', 'direction', 'd'],
  ['text ~ "order by" |', 'join', ''],
  ['status = שלום |', 'join', ''],
] as const)('%s', (query, kind, typed) => {
  expect(at(query)).toMatchObject({ kind, typed })
})

test.each([
  '"Tech lead"|',
  'status = "Done"|',
  '|status = Done',
  'status | = Done',
  'status = | Done',
  'status = Done | AND a = 1',
  'a in (1 |',
  'a in (1, | 2)',
  'a = currentUser(|',
  'a = startOf(1|',
  'a in linkedIssues(DEMO-1, |',
  'a in linkedIssues(DE|, blocks)',
  'status = and |',
  'a = 1 b = |',
  ') |',
  'a = 1) |',
  'status was |',
  'status ~~ |',
  'ORDER |BY a',
  'ORDER BY a DESC |',
  'ORDER BY (|',
  '\\ |',
  'now() |',
])('nothing in %s', (query) => {
  expect(at(query)).toBeUndefined()
})

test('says what a suggestion replaces and what is around it', () => {
  expect(at('a = 1 AND status = "In P|" AND b = 2')).toMatchObject({ from: 19, to: 25, quoted: true, field: 'status', operator: '=' })
  // An open quote reaches to the end, but what follows the caret stays.
  expect(at('status = "In| AND b = 2')).toMatchObject({ from: 9, to: 12 })
  expect(at('status  not i|')).toMatchObject({ from: 8, to: 13 })
  expect(at('status in |')).toMatchObject({ operator: 'in', list: 'before' })
  expect(at('status NOT IN (a, |')).toMatchObject({ operator: 'not in', list: 'inside' })
  expect(at('status = |')?.list).toBeUndefined()
  expect(at('a = 1 |')).toMatchObject({ top: true, first: false })
  expect(at('(a = 1 |')).toMatchObject({ top: false })
  expect(at('|')).toMatchObject({ top: true, first: true })
})

test('never fails, wherever the caret is', () => {
  const query = `!(a = "x\\"y" && 'b c' not in (1, currentUser())) or d is not null ORDER BY "e f" desc, g \\ " 😀`
  for (let i = 0; i <= query.length; i++) {
    for (let j = i; j <= query.length; j++) scan(query.slice(i), j - i)
  }
})
