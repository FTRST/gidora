import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useRoleName } from '../issues/names'
import { isolate, permissionGroups, usePermissionNames } from '../permissions/schemes'

export type Group = {
  operation: 'ANY' | 'ALL'
  conditions: { ruleKey: string; parameters: Record<string, string> }[]
  conditionGroups: Group[]
}
/** Someone that a rule names, such as roleIds:2 or accountIds:allow-assignee. */
export type Choice = string
/** What the editor changes. Each row is met by any of its choices. */
export type Rules = { operation: Group['operation']; rows: Choice[][]; groups: Group[] }

export const maxNames = 50 // as the server
const ruleKey = 'system:restrict-issue-transition'

export function readGroup(g: Schemas['ConditionGroupConfiguration'] | undefined): Group | undefined {
  if (!g) return
  return {
    operation: g.operation!,
    conditions: (g.conditions ?? []).map((r) => ({ ruleKey: r!.ruleKey, parameters: r!.parameters ?? {} })),
    conditionGroups: (g.conditionGroups ?? []).map((x) => readGroup(x ?? undefined)!),
  }
}

/** Roles, groups, permissions and then people, whatever order the parameters have. */
const parameters = ['roleIds', 'groupIds', 'permissionKeys', 'accountIds']
const choices = (r: Group['conditions'][number]): Choice[] =>
  parameters.flatMap((name) => (r.parameters[name] ?? '').split(',').filter(Boolean).map((id) => `${name}:${id}`))

export function read(g?: Group): Rules {
  if (!g) return { operation: 'ANY', rows: [], groups: [] }
  const rows = g.conditions.map(choices)
  // Any name of a single rule is enough, whatever the group says.
  const any = g.operation === 'ANY' || (rows.length === 1 && !g.conditionGroups.length)
  return any
    ? { operation: 'ANY', rows: [...new Set(rows.flat())].map((c) => [c]), groups: g.conditionGroups }
    : { operation: 'ALL', rows, groups: g.conditionGroups }
}

function rule(row: Choice[]) {
  const named: Record<string, string> = {}
  for (const choice of row) {
    const at = choice.indexOf(':')
    const name = choice.slice(0, at)
    named[name] = (named[name] ? named[name] + ',' : '') + choice.slice(at + 1)
  }
  return { ruleKey, parameters: named }
}

export function write({ operation, rows, groups }: Rules): Group | undefined {
  if (!rows.length && !groups.length) return
  const conditions = !rows.length ? [] : operation === 'ANY' ? [rule([...new Set(rows.flat())])] : rows.map(rule)
  return { operation, conditions, conditionGroups: groups }
}

export function names(g?: Group): Choice[] {
  return g ? [...g.conditions.flatMap(choices), ...g.conditionGroups.flatMap(names)] : []
}

export const permissionKeys = permissionGroups.flatMap((g) => g.keys)

/** The names of what rules can stand for. */
export type Named = {
  roles: Schemas['ProjectRole'][]
  groups: { groupId: string; name: string }[]
  people: Record<string, { name: string; active: boolean }>
}

export async function people(ids: string[]) {
  const found: Named['people'] = {}
  for (let n = 0; n < ids.length; n += 50) {
    const { data } = await api.GET('/rest/api/3/user/bulk', { params: { query: { accountId: ids.slice(n, n + 50), maxResults: 50 } } })
    if (!data) throw new Error('The people could not be read.')
    for (const u of data.values ?? []) found[u.accountId ?? ''] = { name: u.displayName ?? '', active: u.active !== false }
  }
  return found
}

/** Says rules in words. */
export function useRuleText(named: () => Named = () => ({ roles: [], groups: [], people: {} })) {
  const { t } = useI18n()
  const roleName = useRoleName()
  const permission = usePermissionNames()

  const role = (r: { id?: number; name?: string }) => t('access.role', { role: isolate(roleName(r)) })
  const group = (name?: string) => t('access.group', { group: isolate(name) })
  const can = (key = '') => t('rules.permission', { permission: permission(key) })

  function choice(c: Choice) {
    const at = c.indexOf(':')
    const id = c.slice(at + 1)
    switch (c.slice(0, at)) {
      case 'roleIds': return role(named().roles.find((r) => String(r.id) === id) ?? { name: id })
      case 'groupIds': return group(named().groups.find((g) => g.groupId === id)?.name ?? id)
      case 'permissionKeys': return can(id)
    }
    if (id === 'allow-assignee') return t('workflow.assignee')
    if (id === 'allow-reporter') return t('workflow.reporter')
    const person = named().people[id]
    return isolate(person?.name || id) + (person?.active === false ? ` (${t('people.inactive')})` : '')
  }
  const list = (operation: Group['operation'], parts: string[]) =>
    parts.length === 1 ? parts[0]! : t(operation === 'ANY' ? 'rules.anyOf' : 'rules.allOf', { list: parts.join(' · ') })
  const row = (r: Choice[]) => list('ANY', r.map(choice))
  function tree(g: Group): string {
    const { operation, rows, groups } = read(g)
    const inner = (text: string, single: boolean) => single || rows.length + groups.length === 1 ? text : `(${text})`
    const parts = [
      ...rows.map((r) => inner(row(r), r.length === 1)),
      ...groups.map((x) => inner(tree(x), names(x).length === 1)),
    ]
    return list(operation, parts)
  }
  /** What someone lacks, from the server. */
  function need({ anyOf }: Schemas['MoveNeed']) {
    if (anyOf.some((c) => c.type === 'other')) return t('issue.notAmong')
    return `${t('workflow.only')} · ` + list('ANY', anyOf.map((c) => {
      switch (c.type) {
        case 'projectRole': return role({ id: Number(c.id), name: c.name })
        case 'group': return group(c.name)
        case 'permission': return can(c.id)
        case 'assignee': return t('workflow.assignee')
        case 'reporter': return t('workflow.reporter')
      }
      return t('rules.chosen')
    }))
  }
  return { choice, row, tree, need }
}
