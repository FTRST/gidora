import type { components } from '../src/api/schema'
import { prioritiesOf } from './data.ts'
import { act, parseActions } from './actions.ts'
import { contextFor, optionsOf } from './contexts.ts'
import type { OperationId } from './contract.ts'
import type { MockIssue, State } from './data.ts'
import { inGroup, projectGroups, rolesOf, seesIssue, typesOf } from './data.ts'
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
  if (Object.values(p).some((v) => v.includes('\0') || [...v].length > 10000)) return 'Invalid action parameter.'
  switch (ruleKey) {
    case 'gidora:notify': {
      const valid = (target: string) => ['reporter', 'assignee', 'watchers'].includes(target)
        || projectGroups(state, projectId).some(({ group }) => target === 'group:' + group.groupId)
        || state.users.some((u) => target === 'user:' + u.accountId && rolesOf(state, projectId, u.accountId).length)
      if (!p.recipients?.split(',').every(valid)) return 'Choose recipients.'
      return Object.keys(p).length === 2 && p.text?.trim() && [...p.text].length <= 1000 && !/[{}]/.test(p.text.replace(/\{issue\.(key|summary|status|url)\}/g, '')) ? '' : 'Check the message and its placeholders.'
    }
    case 'gidora:request': {
      const url = p.url && URL.canParse(p.url) && new URL(p.url)
      if (!url || url.protocol !== 'https:' || url.username || url.password || p.url!.includes('#') || p.url!.length > 2048 || /^(localhost$|127\.|10\.|192\.168\.|169\.254\.|\[::1\])/.test(url.hostname)) return 'Choose a public HTTPS address.'
      return Object.keys(p).length === 2 && p.secret && [...p.secret].length >= 16 && [...p.secret].length <= 255 ? '' : 'Enter a signing secret of 16 to 255 characters.'
    }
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
    parseActions(state, '', [{ ruleKey, parameters: p }], prioritiesOf(state, projectId))
    return ''
  } catch (e) {
    if (e instanceof ApiError) return e.message.replace('Actions of the move "": ', '')
    throw e
  }
}

function targets(state: State, issue: MockIssue, recipients: string) {
  const chosen = new Set(recipients.split(','))
  const people = new Set<string>()
  if (chosen.has('assignee') && issue.assignee) people.add(issue.assignee)
  if (chosen.has('reporter')) people.add(issue.reporter)
  if (chosen.has('watchers')) for (const [id, watching] of issue.watches) if (watching) people.add(id)
  const groups = projectGroups(state, issue.projectId).filter(({ group }) => chosen.has('group:' + group.groupId))
  for (const { accountId } of state.users) {
    if (chosen.has('user:' + accountId) || groups.some(({ group }) => inGroup(state, group, accountId))) people.add(accountId)
  }
  return people.size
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

const week = ['sunday', 'monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday']

/** Start yesterday so even a repeated hour today counts only once. */
function nextRun(schedule: Schemas['AutomationSchedule']) {
  const clock = new Intl.DateTimeFormat('sv-SE', {
    timeZone: schedule.timeZone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
  })
  const now = Date.now()
  let last = ''
  for (let at = Math.floor(now / 60000) * 60000 - 86400000; at < now + 9 * 86400000; at += 60000) {
    const shown = clock.format(at)
    const day = shown.slice(0, 10)
    if (day === last || shown.slice(-5) < schedule.time) continue
    last = day
    if (at > now && schedule.days.some((d) => d === week[new Date(day).getUTCDay()])) return new Date(at).toISOString()
  }
}

function apply(state: State, r: MockRule, body: Partial<Schemas['NewAutomationRule']>): MockRule {
  const { name = r.name, event = r.event, jql = r.jql, active = r.active } = body
  const actions = (body.actions ?? r.actions).map((a) => ({ ...a, parameters: a.parameters ?? {} }))
  if (!state.admins.has(state.me) && [...r.actions, ...actions].some((a) => a.ruleKey === 'gidora:request')) throw new ApiError(403, 'Only server administrators can save rules that send web requests.')
  const requests = r.actions.filter((a) => a.ruleKey === 'gidora:request')
  for (const a of actions) {
    if (a.ruleKey !== 'gidora:request') continue
    const index = requests.findIndex((x) => x.parameters.url === a.parameters.url)
    if (index >= 0) a.parameters = { secret: requests.splice(index, 1)[0]!.parameters.secret!, ...a.parameters }
  }
  const schedule = body.schedule ?? (event === 'scheduled' ? r.schedule : undefined)
  const next: MockRule = { ...r, schedule, nextRun: undefined, name: name.trim(), event, jql: jql.trim(), active, actions, personId: state.me, stopped: undefined, problem: undefined }
  const errors: Record<string, string> = {}
  if (!next.name || [...next.name].length > 100) errors.name = 'Enter a name of up to 100 characters.'
  if (!['created', 'changed', 'moved', 'commented', 'scheduled'].includes(event)) errors.event = 'Choose an event.'
  if (next.jql.includes('\0')) errors.jql = 'Remove null characters.'
  if (event === 'scheduled' && !next.jql) errors.jql = 'Enter a JQL query for the schedule.'
  if (event === 'scheduled' && !schedule) errors.schedule = 'Choose a schedule.'
  if (schedule) {
    if (event !== 'scheduled') errors.schedule = 'Only scheduled rules can have a schedule.'
    if (!schedule.days?.length || new Set(schedule.days).size !== schedule.days.length || schedule.days.some((d) => !week.includes(d))) errors.days = 'Choose different days.'
    if (!/^([01]\d|2[0-3]):(00|15|30|45)$/.test(schedule.time)) errors.time = 'Choose a quarter hour.'
    try {
      if (!schedule.timeZone || !/^[A-Z]/.test(schedule.timeZone)) throw new RangeError()
      new Intl.DateTimeFormat('en', { timeZone: schedule.timeZone })
    } catch {
      errors.timeZone = 'Choose an IANA time zone.'
    }
  }
  if (!actions.length || actions.length > 10) errors.actions = 'Choose 1 to 10 actions.'
  const all = { ...(Object.keys(errors).length ? {} : check(state, next)), ...errors }
  if (Object.keys(all).length) throw new ApiError(400, '', all)
  if (active && schedule) next.nextRun = nextRun(schedule)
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
  const actions = r.actions.map((a): Schemas['AutomationAction'] => {
    if (a.ruleKey !== 'gidora:request') return a
    const url = a.parameters.url!
    return { ruleKey: a.ruleKey, parameters: state.admins.has(state.me) ? { url } : { host: new URL(url).host } }
  })
  return { ...rest, actions, ...(shown ? { jql } : { jqlHidden: true }), ...(problem && (shown || r.stopped !== 'invalidQuery') && { problem }),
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
    const keys = new Set(['summary', ...typesOf(state, id).flatMap((type) => screen(state, id, type.id, undefined, 'edit')).filter((f) => f.edit).map((f) => f.key)])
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
    if (change.active === false && Object.keys(change).length === 1) Object.assign(r, { active: false, nextRun: undefined })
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
  tryAutomationRule(c: Request & { body: { issue?: string } }): Schemas['AutomationTrial'] {
    const { state } = c
    const r = find(c)
    if (!readable(state, r)) throw new ApiError(409, 'The condition of this rule names something that you can’t see, so you can’t try it.')
    const nothing = { matches: false, changes: [], comments: 0 }
    const hosts = r.actions.flatMap((a) => a.ruleKey === 'gidora:request' ? [new URL(a.parameters.url!).host] : [])
    if (hosts.length && !state.admins.has(state.me)) return { ...nothing, problem: 'Only server administrators can try rules that send web requests.' }
    const messages = { ...(hosts.length && { hosts }), ...(r.actions.some((a) => a.ruleKey === 'gidora:notify') && { notify: true }) }
    const wrong = Object.entries(check(state, r)).map(([field, text]) => `${field}: ${text}`).join(' ')
    if (wrong) return { ...nothing, problem: wrong }
    if (r.schedule) {
      const query = parse(r.jql, state).orderBy ? r.jql : r.jql + ' ORDER BY updated ASC, key ASC'
      const found = mockSearch(state, query).filter((i) => i.projectId === r.projectId)
      return { ...nothing, ...(found.length && messages), matches: !!found.length, total: found.length, keys: found.slice(0, 5).map((i) => i.key) }
    }
    if (c.body.issue === undefined || c.body.issue.includes('\0')) throw new ApiError(400, '', { issue: 'Choose an issue.' })
    const issue = state.issues.find((i) => (i.id === c.body.issue || i.key === c.body.issue) && i.projectId === r.projectId && seesIssue(state, i))
    if (!issue) throw notFound('The issue')
    if (r.jql && !mockSearch(state, r.jql).includes(issue)) return nothing
    const copy: MockIssue = { ...structuredClone(issue), changes: [] }
    let comments = 0
    for (const [n, a] of r.actions.entries()) {
      if (a.ruleKey === 'gidora:request') continue
      if (a.ruleKey === 'gidora:notify') {
        if (targets(state, copy, a.parameters.recipients!) > 100) return { ...nothing, matches: true, action: n + 1, problem: 'A rule action can tell at most 100 people.' }
        continue
      }
      if (a.ruleKey === 'gidora:comment') comments++
      else if (a.ruleKey !== 'gidora:move') act(state, copy, [{ id: null, ...a }])
      else if (copy.statusId !== a.parameters.statusId) {
        const move = offered(state, copy).find((m) => m.toStatusReference === a.parameters.statusId)
        if (!move) return { ...nothing, matches: true, action: n + 1, problem: 'No move leads to this status, or its conditions aren’t met.' }
        copy.statusId = move.toStatusReference
      }
    }
    record(state, copy, issue)
    return { ...messages, matches: true, changes: copy.changes.flatMap((x) => c.view.change(x).items ?? []), comments }
  },
})
