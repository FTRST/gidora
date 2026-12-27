import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useChoices } from '../issues/choices'
import { isolate, usePermissionNames } from '../permissions/schemes'
import { useSessionStore } from '../stores/session'
import { actionPeople, core, kindIn, type Action, type ActionNames } from '../workflows/actions'
import { people } from '../workflows/rules'

export type Rule = Schemas['AutomationRule']
export type Change = Omit<Schemas['AutomationRuleChange'], 'version'>

export const all = '/rest/gidora/1/project/{projectIdOrKey}/rule'
export const one = '/rest/gidora/1/project/{projectIdOrKey}/rule/{id}'
export const maxRules = 20 // of a project, as the server
/** A new event needs its name here and the message automation.event.NAME. */
export const events: Rule['event'][] = ['created', 'changed', 'moved', 'commented', 'scheduled']
/** The key of a message that depends on a value. */
export const message = (...parts: string[]) => ['automation', ...parts].join('.')

export type Schedule = Schemas['AutomationSchedule']
export const week: Schedule['days'] = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday']

/** What the dialog changes. */
export interface Draft { name: string; event: Rule['event'] | ''; schedule?: Schedule; jql: string; actions: Action[] }
export const draftOf = (r?: Rule): Draft => ({
  name: r?.name ?? '', event: r?.event ?? '', jql: r?.jql ?? '', actions: r?.actions ?? [],
  ...(r?.schedule && { schedule: { ...r.schedule, days: [...r.schedule.days] } }),
})

const fields = ['name', 'event', 'jql', 'actions'] as const
export type Field = (typeof fields)[number]
const plain = (value: Draft[Field]) => typeof value === 'string' ? value.trim() : JSON.stringify(value.map((a) => [a.ruleKey, Object.entries(a.parameters).sort()]))
/** Keep the event and its schedule together when joining edits. */
const when = (d: Draft) => JSON.stringify([d.event, d.schedule?.time, d.schedule?.timeZone, d.schedule?.days.slice().sort()])

export const differing = (a: Draft, b: Draft) => fields.filter((f) => f === 'event' ? when(a) !== when(b) : plain(a[f]) !== plain(b[f]))

/** Joins what someone entered with what was saved meanwhile. Their own changes win. */
export function rebase(before: Draft, mine: Draft, theirs: Draft): Draft {
  const changed = differing(before, mine)
  const draft = { ...theirs, ...Object.fromEntries(changed.map((f) => [f, mine[f]])) }
  if (changed.includes('event')) draft.schedule = mine.schedule
  return draft
}

/** Reads the names of everything that actions of the project can stand for. */
export function useRuleNames() {
  const { t } = useI18n()
  const { people: assignable } = useChoices()
  return async (project: string, actions: Action[] = []): Promise<ActionNames> => {
    const params = { path: { projectIdOrKey: project } }
    const [settable, types, priorities, found, peopleHere, groups] = await Promise.all([
      api.GET('/rest/gidora/1/project/{projectIdOrKey}/rule-fields', { params }),
      api.GET('/rest/api/3/project/{projectIdOrKey}/statuses', { params }),
      api.GET('/rest/api/3/priority/search', { params: { query: { maxResults: '50' } } }),
      assignable(project),
      api.GET('/rest/gidora/1/project/{projectIdOrKey}/member', { params }),
      api.GET('/rest/gidora/1/project/{projectIdOrKey}/group', { params }),
    ])
    if (!settable.data || !types.data || !priorities.data?.values || !found || !peopleHere.data || !groups.data) throw new Error('The choices could not be read.')
    const custom = settable.data.filter((f) => !(f.id in core)).map((f) => ({ key: f.id, name: f.name ?? '', kind: f.kind, trashed: false, options: f.options }))
    // Each type has the same statuses, those of the project.
    const statuses = new Map(types.data.flatMap((type) => type.statuses ?? []).map((s) => [s.id!, s.name!]))
    const targets = [
      { value: 'assignee', label: t('issue.assignee') }, { value: 'reporter', label: t('issue.reporter') }, { value: 'watchers', label: t('results.watchers') },
      ...groups.data.map((g) => ({ value: 'group:' + g.groupId, label: t('access.group', { group: isolate(g.name) }) })),
      ...peopleHere.data.filter((p) => p.active).map((p) => ({ value: 'user:' + p.accountId, label: p.displayName })),
    ]
    const members = found.filter((o) => o.value)
    const known = new Set(members.map((o) => o.value))
    const others = actionPeople(actions, (key) => kindIn({ fields: custom }, key)).filter((id) => !known.has(id))
    return {
      fields: custom,
      priorities: priorities.data.values.map((p) => ({ id: p.id ?? '', name: p.name ?? '' })),
      people: { ...await people([...new Set(others)]), ...Object.fromEntries(members.map((o) => [o.value, { name: o.label, active: true }])) },
      rule: { targets, statuses: [...statuses].map(([id, name]) => ({ id, name })), assignable: members, core: settable.data.map((f) => f.id).filter((id) => id in core) },
    }
  }
}

/** Says whether a rule is on, or why the server turned it off, and what to do. */
export function useRuleState() {
  const { t } = useI18n()
  const permission = usePermissionNames()
  const session = useSessionStore()
  const mine = (r: Rule) => r.person.accountId === session.user?.accountId

  function state(r: Rule): { title: string; help?: string; problem?: string } {
    const name = isolate(r.person.displayName)
    switch (r.stopped) {
      case 'account': return { title: t('automation.stopped.account', { name }), help: t('automation.help.lost') }
      case 'access': return { title: t('automation.stopped.access', { name }), help: t('automation.help.lost') }
      case 'permission': return {
        title: t('automation.stopped.permission', { name, permission: isolate(permission(r.problem ?? '')) }),
        help: mine(r) ? t('automation.help.myPermission') : t('automation.help.permission', { name }),
      }
      case 'invalidAction': return { title: t('automation.stopped.invalidAction'), help: t('automation.help.invalidAction'), problem: r.problem }
      case 'invalidQuery': return { title: t('automation.stopped.invalidQuery'), help: t('automation.help.invalidQuery'), problem: r.problem }
      case 'failing': return { title: t('automation.stopped.failing'), help: t('automation.help.failing') }
    }
    return r.active ? { title: t('automation.on') } : { title: t('automation.off'), help: t('automation.help.off') }
  }
  return { mine, state }
}
