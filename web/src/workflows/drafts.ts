import type { Schemas } from '../api/client'
import { definition, isNew, migrations, moves, type Flow, type Status } from './graph'
import { names } from './rules'

export type Draft = Schemas['WorkflowDraft']
export type Problem = Schemas['WorkflowDraftProblem']
type Look = { name: string; description?: string; statusCategory: Status['statusCategory'] }

const same = (a: Look, b: Look) => a.name === b.name && (a.description ?? '') === (b.description ?? '') && a.statusCategory === b.statusCategory

/** A draft as the editor shows it. `current` has the shared statuses as they are now. */
export function fromDraft(d: Draft, name: string, current: Status[]): Flow {
  return {
    id: d.workflowId, name, description: d.description, version: { id: d.workflowId, versionNumber: d.baseVersion },
    statuses: d.statuses.map(({ statusReference: id, name, description, statusCategory, seen }) => {
      const now = current.find((s) => s.id === id)
      return now && seen && same({ name, description, statusCategory }, seen) ? { ...now } : { id, name, description, statusCategory }
    }),
    moves: moves(d.transitions),
  }
}

/** The shared statuses, with those that the draft changes as the person saw them then. */
export const seenStatuses = (d: Draft, current: Status[]): Status[] => current.map((s) => {
  const mine = d.statuses.find((x) => x.statusReference === s.id)
  return mine?.seen && !same(mine, mine.seen) ? { id: s.id, ...mine.seen } : s
})

/** What the server stores. `seen` has the shared statuses, and `before` is the last draft. */
export function toDraft(f: Flow, seen: Status[], removed: Status[], targets: Record<string, string>, before?: Draft) {
  const { transitions, description } = definition(f)
  return {
    description, transitions,
    statuses: f.statuses.map(({ id, name, description = '', statusCategory }) => {
      const status = { statusReference: id, name, description, statusCategory }
      if (isNew(id)) return status
      const old = seen.find((s) => s.id === id)
      // A status that was deleted is only known from the draft.
      return { ...status, seen: old ? { name: old.name, description: old.description ?? '', statusCategory: old.statusCategory }
        : before?.statuses.find((s) => s.statusReference === id)?.seen ?? { name, description, statusCategory } }
    }),
    statusMappings: migrations(removed.filter((s) => targets[s.id]), targets),
  }
}

/** Says whether a problem of the saved draft is still there in what is being edited. */
export function remains(p: Problem, saved: Flow, now: Flow) {
  if (p.statusReference) {
    const status = now.statuses.find((s) => s.id === p.statusReference)
    // The editor itself sees what can't be reached.
    return !!status && p.type !== 'unreachable' && (p.type !== 'statusName' || status.name === saved.statuses.find((s) => s.id === status.id)?.name)
  }
  const move = now.moves.find((m) => m.id === p.transitionId)
  const before = saved.moves.find((m) => m.id === p.transitionId)
  if (!move || !before) return false
  if (p.type === 'screen') return move.screenId === before.screenId
  if (p.type === 'rule' && p.id) return names(move.conditions).some((c) => c.endsWith(':' + p.id))
  if (p.type === 'rule') return JSON.stringify(move.conditions) === JSON.stringify(before.conditions)
  return !!move.actions?.some((a) => (!p.id || a.parameters.field === p.id) && before.actions?.some((b) => JSON.stringify(b) === JSON.stringify(a)))
}
