import type { components } from '../src/api/schema'
import { groupsOf, rolesOf, type Condition, type MockIssue, type State } from './data.ts'
import { ApiError } from './errors.ts'
import { can, projectPermissionKeys } from './permissions.ts'

// Who can make a move, with the same rules as internal/rules in the server.
type S = components['schemas']
type Need = S['MoveNeed']
type Parameter = 'roleIds' | 'groupIds' | 'permissionKeys' | 'accountIds'
const key = 'system:restrict-issue-transition'
const maxDepth = 3
const maxNames = 50
const bad = (text: string) => new ApiError(400, `Conditions of a move: ${text}`)
const ids = (list = '') => list.split(',').filter(Boolean)

/** The IDs that a condition has in a parameter, however deep. */
export function named(c: Condition | undefined, parameter: Parameter): string[] {
  return c ? [...c.conditions.flatMap((r) => ids(r.parameters[parameter])), ...c.conditionGroups.flatMap((g) => named(g, parameter))] : []
}
export const workflowsNaming = (s: State, parameter: Parameter, id: string) =>
  s.workflows.filter((f) => f.transitions.some((t) => named(t.conditions, parameter).includes(id))).map((f) => f.name).sort()

export function condition(s: State, sent: unknown): Condition | undefined {
  if (sent == null || sent === '' || (typeof sent === 'object' && !Object.keys(sent).length)) return
  const known: Record<string, (id: string) => boolean> = {
    roleIds: (id) => s.roles.some((r) => String(r.id) === id),
    groupIds: (id) => s.groups.some((g) => g.groupId === id),
    accountIds: (id) => ['allow-assignee', 'allow-reporter'].includes(id) || s.users.some((u) => u.accountId === id),
    // What a scheme can grant.
    permissionKeys: (id) => projectPermissionKeys.includes(id) && id !== 'MODIFY_REPORTER',
  }
  let names = 0
  function rule(value: unknown): Condition['conditions'][number] {
    const { ruleKey, id, parameters: sent, ...rest } = (value ?? {}) as Record<string, unknown>
    if (ruleKey !== key || Object.keys(rest).length || (id != null && typeof id !== 'string') || (sent != null && (typeof sent !== 'object' || Array.isArray(sent)))) throw bad('unsupported rule.')
    const parameters: Record<string, string> = {}
    for (const [name, list] of Object.entries(sent ?? {})) {
      if (list === '') continue
      const all = typeof list === 'string' ? [...new Set(list.split(',').map((x) => x.trim()))].sort() : []
      if (!all.length || !Object.hasOwn(known, name) || !all.every((x) => known[name]!(x))) throw bad(`unsupported name in ${name}.`)
      names += all.length
      if (names > maxNames) throw bad(`name at most ${maxNames} roles, groups, people and permissions in one move.`)
      parameters[name] = all.join(',')
    }
    if (!Object.keys(parameters).length) throw bad('each rule must name someone.')
    return { id: null, ruleKey, parameters }
  }
  function group(value: unknown, depth: number): Condition {
    if (!value || typeof value !== 'object' || Array.isArray(value)) throw bad('send groups.')
    if (depth > maxDepth) throw bad(`use at most ${maxDepth} levels of groups.`)
    const { operation, conditions, conditionGroups, ...rest } = value as Record<string, unknown>
    if ((operation !== 'ANY' && operation !== 'ALL') || Object.keys(rest).length || ![conditions ?? [], conditionGroups ?? []].every(Array.isArray)) throw bad('unsupported group.')
    const out = { operation, conditions: ((conditions ?? []) as unknown[]).map(rule), conditionGroups: ((conditionGroups ?? []) as unknown[]).map((g) => group(g, depth + 1)) } as const
    if (depth > 1 && !out.conditions.length && !out.conditionGroups.length) throw bad('a group inside another one can’t be empty.')
    return { ...out }
  }
  const all = group(sent, 1)
  return all.conditions.length || all.conditionGroups.length ? all : undefined
}

/** What the person who is signed in lacks to make a move. Empty if they can make it. */
export function needs(s: State, i: MockIssue, c?: Condition): Need[] {
  const other: Need[] = [{ anyOf: [{ type: 'other' }] }]
  if (!s.users.some((u) => u.accountId === s.me && u.active)) return other
  if (!c) return []
  const unique = <T>(list: T[]) => [...new Map(list.map((x) => [JSON.stringify(x), x])).values()]
  const roles = rolesOf(s, i.projectId, s.me).map((r) => String(r.id))
  const groups = groupsOf(s, s.me).map((g) => g.groupId)

  function rule(r: Condition['conditions'][number]): Need[] {
    const p = r.parameters
    const met = ids(p.roleIds).some((id) => roles.includes(id))
      || ids(p.groupIds).some((id) => groups.includes(id))
      || ids(p.permissionKeys).some((id) => can(s, id as 'EDIT_ISSUES', i.projectId, s.me, i))
      || ids(p.accountIds).some((id) => id === s.me || (id === 'allow-assignee' && i.assignee === s.me) || (id === 'allow-reporter' && i.reporter === s.me))
    return met ? [] : [{ anyOf: unique([
      ...ids(p.roleIds).map((id) => ({ type: 'projectRole' as const, id, name: s.roles.find((r) => String(r.id) === id)!.name })),
      ...ids(p.groupIds).map((id) => ({ type: 'group' as const, id, name: s.groups.find((g) => g.groupId === id)!.name })),
      ...ids(p.permissionKeys).map((id) => ({ type: 'permission' as const, id })),
      ...ids(p.accountIds).map((id) => ({ type: id === 'allow-assignee' ? 'assignee' as const : id === 'allow-reporter' ? 'reporter' as const : 'user' as const })),
    ]) }]
  }
  function group(g: Condition): Need[] {
    const failed = [...g.conditions.map(rule), ...g.conditionGroups.map(group)].filter((n) => n.length)
    if (g.operation === 'ALL') return unique(failed.flat())
    if (failed.length < g.conditions.length + g.conditionGroups.length) return []
    return failed.every((n) => n.length === 1) ? [{ anyOf: unique(failed.flatMap((n) => n[0]!.anyOf)) }] : other
  }
  return group(c)
}
