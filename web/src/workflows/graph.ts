import type { Schemas } from '../api/client'
import { readActions, type Action } from './actions'
import { readGroup, type Group } from './rules'

export type Status = Schemas['StatusUpdate']
export type Move = {
  id: string
  name: string
  description?: string
  type: 'INITIAL' | 'DIRECTED' | 'GLOBAL'
  toStatusReference: string
  links: { fromStatusReference: string }[]
  /** Who can make it. Without it, everyone who can change the status. */
  conditions?: Group
  screenId?: string
  /** What it does besides changing the status, in this order. */
  actions?: Action[]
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
    moves: moves(f.transitions!),
  }
}

export function moves(transitions: Schemas['WorkflowTransitions'][]): Move[] {
  return transitions.map(m => ({
    id: m.id!, name: m.name!, description: m.description, type: m.type!, toStatusReference: m.toStatusReference!,
    links: (m.links ?? []).map(l => ({ fromStatusReference: l!.fromStatusReference! })),
    screenId: m.transitionScreen?.parameters?.screenId,
    conditions: readGroup(m.conditions),
    actions: readActions(m.actions),
  }))
}

/** Shared statuses have numbers. A new one has a reference until it's saved. */
export const isNew = (id: string) => !/^\d+$/.test(id)

export function definition(f: Flow) {
  return {
    description: f.description,
    statuses: f.statuses.map(s => ({ statusReference: s.id, properties: {} })),
    transitions: f.moves.map(({ conditions, screenId, actions, ...move }) => ({
      ...move, ...(conditions && { conditions }), ...(actions?.length && { actions }),
      transitionScreen: screenId ? { ruleKey: 'system:transition-screen', parameters: { screenId } } : null,
    })),
  }
}

export function nextMove(f: Flow, target: Status): Move {
  const used = new Set(f.moves.map(m => m.id))
  let id = 1
  while (used.has(String(id))) id++
  return { id: String(id), name: target.name, type: 'GLOBAL', toStatusReference: target.id, links: [] }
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

/** The move with an action that the server refused. */
export function wrongAction(error: unknown) {
  const message = (error as Schemas['ErrorCollection'] | undefined)?.errorMessages?.[0]
  return message?.match(/^Actions of the move "(.*)": /s)?.[1]
}
