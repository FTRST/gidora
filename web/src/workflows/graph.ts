import type { Schemas } from '../api/client'

export type Status = Schemas['StatusUpdate']
export type Move = {
  id: string
  name: string
  description?: string
  type: 'INITIAL' | 'DIRECTED' | 'GLOBAL'
  toStatusReference: string
  links: { fromStatusReference: string }[]
  /** Who may make it: IDs of roles, allow-assignee and allow-reporter. Empty means everyone. */
  who: string[]
  screenId?: string
}
export type Flow = {
  id: string
  name: string
  description?: string
  version: Schemas['DocumentVersion']
  statuses: Status[]
  moves: Move[]
}

export function graph(f: Schemas['JiraWorkflow'], statuses: Status[]): Flow {
  return {
    id: f.id!, name: f.name!, version: f.version!, description: f.description,
    statuses: f.statuses!.map(s => {
      const status = statuses.find(x => x.id === s.statusReference)
      if (!status) throw new Error()
      return { ...status }
    }),
    moves: f.transitions!.map(m => ({
      id: m.id!, name: m.name!, description: m.description, type: m.type!, toStatusReference: m.toStatusReference!,
      links: (m.links ?? []).map(l => ({ fromStatusReference: l!.fromStatusReference! })),
      screenId: m.transitionScreen?.parameters?.screenId,
      who: Object.values(m.conditions?.conditions?.[0]?.parameters ?? {}).flatMap(v => v.split(',')).sort(),
    })),
  }
}

function conditions(who: string[]) {
  const people = who.filter(x => x.startsWith('allow-'))
  const roles = who.filter(x => !people.includes(x))
  return {
    operation: 'ANY' as const,
    conditions: [{ ruleKey: 'system:restrict-issue-transition', parameters: {
      ...(roles.length && { roleIds: roles.join(',') }), ...(people.length && { accountIds: people.join(',') }),
    } }],
  }
}

export function definition(f: Flow) {
  return {
    description: f.description,
    statuses: f.statuses.map(s => ({ statusReference: s.id, properties: {} })),
    transitions: f.moves.map(({ who, screenId, ...move }) => ({
      ...move, ...(who.length && { conditions: conditions(who) }),
      transitionScreen: screenId ? { ruleKey: 'system:transition-screen', parameters: { screenId } } : null,
    })),
  }
}

export function nextMove(f: Flow, target: Status): Move {
  const used = new Set(f.moves.map(m => m.id))
  let id = 1
  while (used.has(String(id))) id++
  return { id: String(id), name: target.name, type: 'GLOBAL', toStatusReference: target.id, links: [], who: [] }
}

export function destinations(f: Flow, id: string) {
  const targets = new Set(f.moves.filter(m => m.type === 'GLOBAL' || m.links.some(l => l.fromStatusReference === id)).map(m => m.toStatusReference))
  return f.statuses.filter(s => s.id !== id && targets.has(s.id))
}

export function reachable(f: Flow) {
  const reached = new Set([f.moves.find(m => m.type === 'INITIAL')!.toStatusReference])
  for (const id of reached) for (const s of destinations(f, id)) reached.add(s.id)
  return reached
}

export function migrations(removed: Status[], targets: Record<string, string>) {
  return removed.map(s => ({ oldStatusReference: s.id, newStatusReference: targets[s.id]! }))
}

export function missingNames(error: unknown) {
  const message = (error as Schemas['ErrorCollection'] | undefined)?.errorMessages?.[0]
  return message?.match(/^Choose replacements for (.*)\.$/s)?.[1]
}
