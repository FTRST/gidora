import { expect, it } from 'vitest'
import { names, read, write, type Group } from './rules'

const rule = (parameters: Record<string, string>) => ({ ruleKey: 'system:restrict-issue-transition', parameters })
const group = (operation: Group['operation'], conditions: Group['conditions'], conditionGroups: Group[] = []): Group => ({ operation, conditions, conditionGroups })

it('has nothing to say without rules', () => {
  expect(read()).toEqual({ operation: 'ANY', rows: [], groups: [] })
  expect(write(read())).toBeUndefined()
})

it('shows each name on its own when any of them is enough, and saves them as one rule', () => {
  const several = group('ANY', [rule({ accountIds: 'allow-assignee,mei', roleIds: '1,2' }), rule({ roleIds: '2', groupIds: 'g' })])
  const rules = read(several)
  expect(rules.rows).toEqual([['roleIds:1'], ['roleIds:2'], ['accountIds:allow-assignee'], ['accountIds:mei'], ['groupIds:g']])
  expect(write(rules)).toEqual(group('ANY', [rule({ roleIds: '1,2', accountIds: 'allow-assignee,mei', groupIds: 'g' })]))
})

it('does not ask for all names of a single rule, whatever its group says', () => {
  expect(read(group('ALL', [rule({ roleIds: '1,2' })]))).toEqual({ operation: 'ANY', rows: [['roleIds:1'], ['roleIds:2']], groups: [] })
})

it('keeps the rules of all apart, with the names that each allows', () => {
  const all = group('ALL', [rule({ roleIds: '1,2' }), rule({ permissionKeys: 'EDIT_ISSUES' })])
  const rules = read(all)
  expect(rules).toEqual({ operation: 'ALL', rows: [['roleIds:1', 'roleIds:2'], ['permissionKeys:EDIT_ISSUES']], groups: [] })
  expect(write(rules)).toEqual(all)
  // Without the second rule the first still means either role.
  expect(write({ ...rules, rows: rules.rows.slice(0, 1) })).toEqual(group('ALL', [rule({ roleIds: '1,2' })]))
  expect(write({ ...rules, operation: 'ANY' })).toEqual(group('ANY', [rule({ roleIds: '1,2', permissionKeys: 'EDIT_ISSUES' })]))
})

it('keeps nested groups, also without other rules', () => {
  const inner = group('ALL', [rule({ roleIds: '1' }), rule({ accountIds: 'a:b' })])
  const nested = group('ANY', [rule({ groupIds: 'g' })], [inner])
  expect(write(read(nested))).toEqual(nested)
  expect(write({ operation: 'ANY', rows: [], groups: [inner] })).toEqual(group('ANY', [], [inner]))
  expect(names(nested)).toEqual(['groupIds:g', 'roleIds:1', 'accountIds:a:b'])
  // One rule beside a group of its own under ALL isn't a single rule.
  expect(read(group('ALL', [rule({ roleIds: '1,2' })], [inner])).operation).toBe('ALL')
})
