import { randomUUID } from 'node:crypto'
import type { components } from '../src/api/schema'
import { parseActions } from './actions.ts'
import type { State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { condition } from './rules.ts'
import { admin, changeStatuses, flow, lookup, present, save, snapshot, write, type RecordChange } from './workflows.ts'

// Drafts of workflows, as internal/workflows/drafts.go in the server. A rule or action
// that isn't supported at all is a problem here, where the server refuses it at once.
type S = components['schemas']
type Draft = S['WorkflowDraft']
type Kind = S['WorkflowDraftProblem']['type']

const edited = (d: S['WorkflowDraftStatus']) =>
  !!d.seen && (d.name !== d.seen.name || (d.description ?? '') !== d.seen.description || d.statusCategory !== d.seen.statusCategory)

function problems(s: State, d: Draft): Draft['problems'] {
  const out: Draft['problems'] = []
  const refs = d.statuses.map((x) => x.statusReference)
  const names = new Map(s.statuses.map((x) => [x.id, x.name.toLowerCase()]))
  const status = (type: Kind, statusReference: string) => out.push({ type, statusReference })
  const rename = ({ statusReference: ref, name }: S['WorkflowDraftStatus']) => {
    if ([...names].some(([id, taken]) => id !== ref && taken === name.toLowerCase())) status('statusName', ref)
    else names.set(ref, name.toLowerCase())
  }
  for (const x of d.statuses) if (!x.seen) rename(x)
  for (const x of d.statuses) {
    if (!x.seen) continue
    const old = lookup(s, x.statusReference)
    if (!old) {
      status('statusDeleted', x.statusReference)
      continue
    }
    const now = present(old)
    const same = (a: { name: string; description?: string; statusCategory: string }) =>
      a.name === now.name && (a.description ?? '') === now.description && a.statusCategory === now.statusCategory
    if (!edited(x) || same(x)) continue
    if (same(x.seen)) rename(x)
    else status('statusChanged', x.statusReference)
  }
  for (const t of d.transitions) {
    const move = (type: Kind, id?: string) => out.push({ type, transitionId: t.id, ...(id && { id }) })
    const screen = t.transitionScreen?.parameters?.screenId
    if (screen && !s.screens.screens.some((x) => x.id === screen)) move('screen', screen)
    try {
      condition(s, t.conditions)
    } catch {
      move('rule')
    }
    for (const a of t.actions ?? []) {
      try {
        parseActions(s, t.name ?? '', [a])
      } catch {
        move('action', a?.parameters?.field)
      }
    }
  }
  const reached = new Set<string>()
  for (const _ of refs) for (const t of d.transitions) {
    if (t.type !== 'DIRECTED' || t.links?.some((l) => reached.has(l?.fromStatusReference ?? ''))) reached.add(t.toStatusReference ?? '')
  }
  for (const ref of refs) if (!reached.has(ref)) status('unreachable', ref)
  return out
}

function seen(s: State, id: string, revision: unknown) {
  if (!revision) throw new ApiError(400, '', { revision: 'Send the revision that you read.' })
  const draft = s.drafts.get(id)
  if (!draft) throw notFound('The draft')
  if (draft.revision !== revision) throw new ApiError(409, 'The draft changed.')
  return draft
}

export function draftHandlers(record: RecordChange): Pick<Handlers, 'getWorkflowDrafts' | 'saveWorkflowDraft' | 'discardWorkflowDraft' | 'publishWorkflowDraft'> {
  return {
    getWorkflowDrafts: ({ state }) => {
      admin(state)
      return [...state.drafts.values()].map((d) => ({ ...d, problems: problems(state, d) }))
    },
    saveWorkflowDraft: ({ state, params, body }) => write(state, (s) => {
      const f = flow(s, params.id!)
      const old = s.drafts.get(f.id)
      if (old?.revision !== body.revision) throw new ApiError(409, 'The draft changed.')
      const baseVersion = body.baseVersion ?? old?.baseVersion ?? 0
      if (baseVersion < 1 || baseVersion > f.version.versionNumber) throw new ApiError(400, '', { baseVersion: 'Send the version of the workflow that you read.' })
      const refs = (body.statuses ?? []).map((x) => x.statusReference)
      if (!refs.length || new Set(refs).size !== refs.length || body.statuses.some((x) => !x.name?.trim() || /^\d+$/.test(x.statusReference) !== !!x.seen)) throw new ApiError(400, 'Invalid statuses.')
      const moves = body.transitions ?? []
      if (moves.filter((t) => t.type === 'INITIAL').length !== 1 || new Set(moves.map((t) => t.id)).size !== moves.length ||
        moves.some((t) => !t.name?.trim() || !refs.includes(t.toStatusReference ?? '') || (t.type === 'DIRECTED') !== !!t.links?.length ||
          t.links?.some((l) => !refs.includes(l?.fromStatusReference ?? '')))) throw new ApiError(400, 'Invalid transition.')
      const me = s.users.find((u) => u.accountId === s.me)!
      const draft: Draft = {
        workflowId: f.id, revision: randomUUID(), baseVersion, changedBy: { accountId: me.accountId, displayName: me.displayName }, changedAt: new Date().toISOString(),
        description: body.description ?? '', statuses: body.statuses, transitions: moves, statusMappings: body.statusMappings ?? [], problems: [],
      }
      s.drafts.set(f.id, draft)
      return { ...draft, problems: problems(s, draft) }
    }),
    discardWorkflowDraft: ({ state, params, query }) => write(state, (s) => {
      seen(s, params.id!, query.get('revision'))
      s.drafts.delete(params.id!)
      return undefined
    }),
    publishWorkflowDraft: ({ state, params, body }) => write(state, (s) => {
      const d = seen(s, params.id!, body.revision)
      const f = flow(s, d.workflowId)
      if (d.baseVersion !== f.version.versionNumber) throw new ApiError(409, 'The workflow has changed since this draft was started.')
      if (problems(s, d).length) throw new ApiError(400, 'Repair the draft first.')
      const refs = d.statuses.map((x) => x.statusReference)
      const before = f.statuses.map((x) => x.statusReference)
      save(s, {
        statuses: d.statuses.filter((x) => !x.seen).map(({ statusReference, name, description, statusCategory }) => ({ statusReference, name, description, statusCategory })),
        workflows: [{
          id: f.id, version: f.version, description: d.description, statuses: refs.map((statusReference) => ({ statusReference, properties: {} })),
          transitions: d.transitions.map((t) => ({ ...t, transitionScreen: t.transitionScreen ?? null })) as S['TransitionUpdateDTO'][],
          defaultStatusMappings: d.statusMappings.filter((m) => before.includes(m.oldStatusReference) && !refs.includes(m.oldStatusReference) && refs.includes(m.newStatusReference)),
        }],
      }, false, record)
      const edits = d.statuses.filter(edited).map((x) => ({ id: x.statusReference, name: x.name, description: x.description, statusCategory: x.statusCategory }))
      if (edits.length) {
        changeStatuses(s, edits, record)
        snapshot(s, f)
      }
      s.drafts.delete(f.id)
      return undefined
    }),
  }
}
