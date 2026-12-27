import { inGroup, rolesOf, seesIssue, watcherIds, type MockIssue, type NotificationScheme, type State } from './data.ts'

type Line = NotificationScheme['lines'][number]
/** MostThrough in internal/notifications. */
const mostThrough = 100

export const schemeOf = (state: State, project: string) => state.notificationSchemes.find((s) => s.id === (state.projectNotifications.get(project) ?? 1))!

/** Who hears of an event through the scheme of the project. Roles and groups that reach too many reach nobody. */
export function throughScheme(state: State, issue: MockIssue, events: number[]) {
  const lines = schemeOf(state, issue.projectId).lines.filter((l) => events.includes(l.event))
  const through = (l: Line) => state.users.map((u) => u.accountId).filter((id) => seesIssue(state, issue, id) && (l.kind === 'Group'
    ? state.groups.some((g) => g.groupId === l.value && inGroup(state, g, id))
    : l.kind === 'ProjectRole' && rolesOf(state, issue.projectId, id).some((r) => String(r.id) === l.value)))
  const tooMany = new Set(lines.flatMap(through)).size > mostThrough
  return lines.flatMap((l) => {
    const direct: Partial<Record<Line['kind'], () => (string | null | undefined)[]>> = {
      CurrentAssignee: () => [issue.assignee], Reporter: () => [issue.reporter], AllWatchers: () => watcherIds(state, issue), User: () => [l.value],
      ProjectLead: () => [state.projects.find((p) => p.id === issue.projectId)?.leadAccountId],
      UserCustomField: () => state.fields.some((f) => f.id === l.value && !f.trashed) ? (issue.custom?.[l.value!] ?? []) as string[] : [],
    }
    const people = direct[l.kind]?.() ?? (tooMany ? [] : through(l))
    return people.flatMap((id) => id ? [{ event: l.event, id }] : [])
  })
}
