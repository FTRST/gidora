import type { components } from '../src/api/schema'
import { act, parseActions } from './actions.ts'
import { contextFor, optionsOf } from './contexts.ts'
import type { OperationId } from './contract.ts'
import type { MockIssue, State } from './data.ts'
import { seesIssue, typesOf } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context } from './handlers.ts'
import { mockSearch, parse } from './jql.ts'
import { can, findProject, requireAccess } from './permissions.ts'
import { screen } from './screens.ts'
import { flowOf, offered } from './workflows.ts'

type Schemas = components['schemas']
type Run = Omit<Schemas['AutomationRun'], 'issue'> & { issueId: string }
export type MockRule = Omit<Schemas['AutomationRule'], 'person' | 'jqlHidden' | 'takenOver' | 'jql'> & { projectId: string; jql: string; personId: string; runs: Run[] }
type Request = Pick<Context<OperationId>, 'state' | 'view' | 'params'>
type Recorder = (state: State, issue: MockIssue, before: MockIssue) => void

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()
/** One that works, and one that the server turned off. */
export function initialRules(): MockRule[] {
  const base = { projectId: '10000', version: 1, created: ago(9000), changed: ago(9000) }
  return [
    { ...base, id: '1', name: 'Urgent issues go to Mei', personId: 'user-ada', event: 'changed', jql: 'labels = urgent', active: true,
      actions: [
        { ruleKey: 'system:change-assignee', parameters: { type: 'to-selected-user', accountId: 'user-mei' } },
        { ruleKey: 'gidora:comment', parameters: { text: 'This is urgent, so it is with Mei now.' } },
      ],
      runs: [
        { id: '12', time: ago(5), issueId: '20004' },
        { id: '11', time: ago(60), issueId: '20001', action: 2, problem: 'You don’t have permission to make this change.' },
      ] },
    { ...base, id: '2', name: 'Start again after a comment', personId: 'user-ada', event: 'commented', jql: '', active: false, stopped: 'invalidAction',
      problem: 'Action 1: Choose a status of the project in statusId.', actions: [{ ruleKey: 'gidora:move', parameters: { statusId: '99' } }], runs: [] },
  ]
}

const needs: Record<string, Parameters<typeof can>[1]> = {
  'system:update-field': 'EDIT_ISSUES', 'system:change-assignee': 'ASSIGN_ISSUES', 'gidora:move': 'TRANSITION_ISSUES', 'gidora:comment': 'ADD_COMMENTS',
}

/** Everyone sees that it was a rule. Only those who administer its project see which one. */
export function markOf(state: State, id: string): Schemas['HistoryMetadata'] {
  const type = 'gidora:rule'
  const rule = state.rules.find((r) => r.id === id)
  return { type, ...(rule && can(state, 'ADMINISTER_PROJECTS', rule.projectId) && { generator: { id, type, displayName: rule.name } }) }
}

function works(state: State, jql: string) {
  try {
    parse(jql, state)
    return ''
  } catch (e) {
    if (e instanceof Error) return e.message
    throw e
  }
}
const readable = (state: State, r: MockRule) => !r.jql || r.personId === state.me || state.admins.has(state.me) || !works(state, r.jql)

function wrongAction(state: State, projectId: string, { ruleKey, parameters: p }: Schemas['AutomationAction']): string {
  const only = (name: string) => Object.keys(p).filter((k) => k !== name).map((k) => `unsupported parameter ${k}.`)[0] ?? ''
  switch (ruleKey) {
    case 'gidora:move':
      return flowOf(state, projectId).statuses.some((s) => s.statusReference === p.statusId) ? only('statusId') : 'Choose a status of the project in statusId.'
    case 'gidora:comment':
      return p.text?.trim() ? only('text') : 'Enter a comment.'
    case 'system:change-assignee':
      if (!['to-selected-user', 'to-unassigned'].includes(p.type ?? '')) return 'choose the type to-selected-user or to-unassigned.'
      if (p.type === 'to-selected-user' && !(state.users.some((u) => u.accountId === p.accountId && u.active) && can(state, 'ASSIGNABLE_USER', projectId, p.accountId))) return 'Choose an active project member who can be assigned issues.'
      break
    case 'system:update-field': break
    default: return 'this rule isn’t supported.'
  }
  try {
    parseActions(state, '', [{ ruleKey, parameters: p }])
    return ''
  } catch (e) {
    if (e instanceof ApiError) return e.message.replace('Actions of the move "": ', '')
    throw e
  }
}

/** What stops a rule from working for whoever asks. */
function check(state: State, r: MockRule) {
  const errors: Record<string, string> = {}
  const lacking = r.actions.find((a) => needs[a.ruleKey] && !can(state, needs[a.ruleKey]!, r.projectId))
  if (lacking) errors.actions = 'You don’t have the permission for an action, and a rule does nothing that you can’t do.'
  else {
    const n = r.actions.findIndex((a) => wrongAction(state, r.projectId, a))
    if (n >= 0) errors.actions = `Action ${n + 1}: ${wrongAction(state, r.projectId, r.actions[n]!)}`
  }
  const jql = works(state, r.jql)
  if (jql) errors.jql = jql
  return errors
}

function apply(state: State, r: MockRule, body: Partial<Schemas['NewAutomationRule']>): MockRule {
  const { name = r.name, event = r.event, jql = r.jql, active = r.active } = body
  const actions = (body.actions ?? r.actions).map((a) => ({ ...a, parameters: a.parameters ?? {} }))
  const next = { ...r, name: name.trim(), event, jql: jql.trim(), active, actions, personId: state.me, stopped: undefined, problem: undefined }
  const errors: Record<string, string> = {}
  if (!next.name || [...next.name].length > 100) errors.name = 'Enter a name of up to 100 characters.'
  if (!['created', 'changed', 'moved', 'commented'].includes(event)) errors.event = 'Choose created, changed, moved or commented.'
  if (!actions.length || actions.length > 10) errors.actions = 'Choose 1 to 10 actions.'
  const all = { ...(Object.keys(errors).length ? {} : check(state, next)), ...errors }
  if (Object.keys(all).length) throw new ApiError(400, '', all)
  return next
}

function projectOf({ state, params }: Request) {
  const project = findProject(state, params.projectIdOrKey)
  requireAccess(state, project.id)
  return project
}
function find(c: Request) {
  const project = projectOf(c)
  const found = c.state.rules.find((r) => r.id === c.params.id && r.projectId === project.id)
  if (!found) throw notFound('The rule')
  return found
}
function show({ state, view }: Request, r: MockRule): Schemas['AutomationRule'] {
  const { projectId: _, personId, runs: __, jql, problem, ...rest } = r
  const shown = readable(state, r)
  return { ...rest, ...(shown ? { jql } : { jqlHidden: true }), ...(problem && (shown || r.stopped !== 'invalidQuery') && { problem }),
    person: view.user(state.users.find((u) => u.accountId === personId)!) }
}

/** The mock keeps rules and tries them, but carries none out by itself. */
export const automationHandlers = (record: Recorder) => ({
  getAutomationRules(c: Request) {
    const project = projectOf(c)
    return c.state.rules.filter((r) => r.projectId === project.id).sort((a, b) => a.name.localeCompare(b.name)).map((r) => show(c, r))
  },
  createAutomationRule(c: Request & { body: Schemas['NewAutomationRule'] }) {
    const { id: projectId } = projectOf(c)
    const time = new Date().toISOString()
    const empty: MockRule = { id: '', projectId, name: '', event: 'created', jql: '', actions: [], active: true, personId: c.state.me, version: 1, created: time, changed: time, runs: [] }
    const made = apply(c.state, empty, c.body)
    if (c.state.rules.filter((r) => r.projectId === projectId).length >= 20) throw new ApiError(409, 'A project can have at most 20 rules. Delete one first.')
    made.id = String(c.state.nextId++)
    c.state.rules.push(made)
    return show(c, made)
  },
  getAutomationFields(c: Request): Schemas['AutomationField'][] {
    const { state } = c
    const { id } = projectOf(c)
    const keys = new Set(['summary', ...typesOf(state, id).flatMap((type) => screen(state, id, type.id)).filter((f) => f.edit).map((f) => f.key)])
    return [...keys].flatMap((key) => {
      if (['summary', 'description', 'labels', 'priority', 'duedate'].includes(key)) return [{ id: key, kind: key }]
      const f = state.fields.find((x) => x.id === key)
      const context = f && contextFor(f, id)
      if (!context) return []
      const options = optionsOf(f, context).map((o) => ({ id: o.id, value: o.value, disabled: o.disabled }))
      return [{ id: key, name: f.name, kind: f.kind, ...(f.kind.endsWith('select') && { options }) }]
    })
  },
  getAutomationRule: (c: Request) => show(c, find(c)),
  changeAutomationRule(c: Request & { body: Schemas['AutomationRuleChange'] }) {
    const r = find(c)
    const { version, ...change } = c.body
    if (version !== r.version) throw new ApiError(409, 'Someone else changed this rule. Load it again.')
    const before = r.personId
    if (change.active === false && Object.keys(change).length === 1) r.active = false
    else {
      if (change.jql === undefined && !readable(c.state, r)) {
        throw new ApiError(400, '', { jql: 'The rule would act for you, and its condition names something that you can’t see. Enter another condition.' })
      }
      Object.assign(r, apply(c.state, r, change))
    }
    Object.assign(r, { version: version + 1, changed: new Date().toISOString() })
    return { ...show(c, r), ...(before !== r.personId && { takenOver: true }) }
  },
  deleteAutomationRule(c: Request) {
    const found = find(c)
    c.state.rules = c.state.rules.filter((r) => r !== found)
    return undefined
  },
  getAutomationRuns(c: Request & { query: URLSearchParams }): Schemas['AutomationRuns'] {
    const all = find(c).runs.flatMap(({ issueId, ...run }) => {
      const issue = c.state.issues.find((i) => i.id === issueId)
      return issue && seesIssue(c.state, issue) ? [{ ...run, issue: { id: issue.id, key: issue.key } }] : []
    })
    const startAt = Number(c.query.get('startAt') ?? 0), maxResults = Math.min(100, Number(c.query.get('maxResults') ?? 20))
    const values = all.slice(startAt, startAt + maxResults)
    return { values, startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length }
  },
  tryAutomationRule(c: Request & { body: { issue: string } }): Schemas['AutomationTrial'] {
    const { state } = c
    const r = find(c)
    if (!readable(state, r)) throw new ApiError(409, 'The condition of this rule names something that you can’t see, so you can’t try it.')
    const issue = state.issues.find((i) => (i.id === c.body.issue || i.key === c.body.issue) && i.projectId === r.projectId && seesIssue(state, i))
    if (!issue) throw notFound('The issue')
    const nothing = { matches: false, changes: [], comments: 0 }
    const wrong = Object.entries(check(state, r)).map(([field, text]) => `${field}: ${text}`).join(' ')
    if (wrong) return { ...nothing, problem: wrong }
    if (r.jql && !mockSearch(state, r.jql).includes(issue)) return nothing
    const copy: MockIssue = { ...structuredClone(issue), changes: [] }
    let comments = 0
    for (const [n, a] of r.actions.entries()) {
      if (a.ruleKey === 'gidora:comment') comments++
      else if (a.ruleKey !== 'gidora:move') act(state, copy, [{ id: null, ...a }])
      else if (copy.statusId !== a.parameters.statusId) {
        const move = offered(state, copy).find((m) => m.toStatusReference === a.parameters.statusId)
        if (!move) return { ...nothing, matches: true, action: n + 1, problem: 'No move leads to this status, or its conditions aren’t met.' }
        copy.statusId = move.toStatusReference
      }
    }
    record(state, copy, issue)
    return { matches: true, changes: copy.changes.flatMap((x) => c.view.change(x).items ?? []), comments }
  },
})
