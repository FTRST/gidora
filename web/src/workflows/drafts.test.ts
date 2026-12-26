import { expect, it } from 'vitest'
import { fromDraft, remains, seenStatuses, toDraft, type Draft } from './drafts'
import type { Status } from './graph'

const status = (id: string, name: string): Status => ({ id, name, description: '', statusCategory: 'DONE' })
const seen = (name: string) => ({ name, description: '', statusCategory: 'DONE' as const })
const rule = { operation: 'ANY' as const, conditions: [{ ruleKey: 'system:restrict-issue-transition', parameters: { roleIds: '10,2' } }], conditionGroups: [] }
const action = { ruleKey: 'system:update-field', parameters: { field: 'customfield_1', mode: 'replace', value: 'x' } }
const draft: Draft = {
  workflowId: 'flow', revision: 'r', baseVersion: 3, changedBy: { accountId: 'ada', displayName: 'Ada Bello' }, changedAt: '2026-12-26T10:00:00Z', description: '', problems: [],
  statuses: [
    { statusReference: '1', ...seen('One'), seen: seen('One') },
    { statusReference: '2', ...seen('Mine'), seen: seen('Two') },
    { statusReference: '3', ...seen('Three'), seen: seen('Three') },
    { statusReference: 'new-1', ...seen('New') },
  ],
  transitions: [
    { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: '1' },
    { id: '1', name: 'Go', type: 'GLOBAL', toStatusReference: '2', conditions: rule, actions: [action], transitionScreen: { ruleKey: 'system:transition-screen', parameters: { screenId: '7' } } },
  ],
  statusMappings: [{ oldStatusReference: '9', newStatusReference: '1' }],
}
// Others renamed 1 and 2, and deleted 3.
const current = [status('1', 'First'), status('2', 'Theirs'), status('9', 'Nine')]

it('follows shared statuses that the draft leaves alone, and keeps its own changes', () => {
  const flow = fromDraft(draft, 'Flow', current)
  expect(flow.statuses.map((s) => s.name)).toEqual(['First', 'Mine', 'Three', 'New'])
  expect(flow.version.versionNumber).toBe(3)
  expect(seenStatuses(draft, current).map((s) => s.name)).toEqual(['First', 'Two', 'Nine'])
})

it('sends back what the person saw, and no more replacements than needed', () => {
  const flow = fromDraft(draft, 'Flow', current)
  const sent = toDraft(flow, seenStatuses(draft, current), [current[2]!], { 9: '1', 8: '1' }, draft)
  expect(sent.statuses).toEqual([
    { statusReference: '1', ...seen('First'), seen: seen('First') },
    { statusReference: '2', ...seen('Mine'), seen: seen('Two') },
    { statusReference: '3', ...seen('Three'), seen: seen('Three') },
    { statusReference: 'new-1', ...seen('New') },
  ])
  expect(sent.statusMappings).toEqual(draft.statusMappings)
})

it('forgets a problem once its cause is gone', () => {
  const saved = fromDraft(draft, 'Flow', current)
  const go = saved.moves[1]!
  const change = (part: object) => ({ ...saved, moves: [saved.moves[0]!, { ...go, ...part }] })
  for (const [problem, change_, left] of [
    [{ type: 'statusDeleted', statusReference: '3' }, saved, true],
    [{ type: 'statusDeleted', statusReference: '3' }, { ...saved, statuses: saved.statuses.slice(0, 2) }, false],
    [{ type: 'statusName', statusReference: 'new-1' }, { ...saved, statuses: saved.statuses.map((s) => ({ ...s, name: s.name + '!' })) }, false],
    [{ type: 'unreachable', statusReference: 'new-1' }, saved, false],
    [{ type: 'screen', transitionId: '1', id: '7' }, change({ name: 'Gone' }), true],
    [{ type: 'screen', transitionId: '1', id: '7' }, change({ screenId: undefined }), false],
    [{ type: 'rule', transitionId: '1', id: '10' }, change({ actions: undefined }), true],
    [{ type: 'rule', transitionId: '1', id: '10' }, change({ conditions: undefined }), false],
    [{ type: 'action', transitionId: '1', id: 'customfield_1' }, change({ conditions: undefined }), true],
    [{ type: 'action', transitionId: '1', id: 'customfield_1' }, change({ actions: [{ ...action, parameters: { ...action.parameters, value: 'y' } }] }), false],
    [{ type: 'action', transitionId: '1', id: 'customfield_1' }, { ...saved, moves: saved.moves.slice(0, 1) }, false],
  ] as const) expect(remains(problem, saved, change_), JSON.stringify([problem, left])).toBe(left)
})
