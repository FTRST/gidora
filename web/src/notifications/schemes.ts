import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useRoleName } from '../issues/names'
import { isolate } from '../permissions/schemes'

/** What the server always sends for a scheme. */
export type NotificationScheme = Schemas['NotificationScheme'] & { id: number; name: string; version: number; default: boolean; projects: number[] }
export type Recipient = Schemas['EventNotification']
export type Line = { event: number; recipient: Recipient }

/** The published IDs of the events that a scheme can tell people about. */
export const schemeEvents = [
  { id: 1, text: 'webhook.event.issue_created' },
  { id: 2, text: 'told.event.updated', hint: 'told.event.updatedHint' },
  { id: 3, text: 'told.event.assigned' },
  { id: 4, text: 'told.event.finished' },
  { id: 7, text: 'told.event.reopened' },
  { id: 13, text: 'told.event.status' },
  { id: 6, text: 'webhook.event.comment_created' },
  { id: 14, text: 'webhook.event.comment_updated' },
  { id: 10, text: 'webhook.event.worklog_created' },
]

/** Who can hear of an event, and what to call them. */
export const recipientKinds = {
  CurrentAssignee: 'workflow.assignee', Reporter: 'workflow.reporter', AllWatchers: 'watch.people', ProjectLead: 'access.lead',
  ProjectRole: 'members.role', Group: 'groups.group', User: 'members.person', UserCustomField: 'schemes.people',
} as const
export type RecipientKind = keyof typeof recipientKinds

/** Reads every page of the list, or nothing if one fails. */
export async function readSchemes() {
  const list: NotificationScheme[] = []
  for (let last = false; !last;) {
    const { data } = await api.GET('/rest/api/3/notificationscheme', { params: { query: { startAt: String(list.length) } } })
    if (!data) return
    list.push(...data.values as NotificationScheme[])
    last = data.isLast !== false || !data.values?.length
  }
  return list
}

/** Everyone that a scheme tells, by event. */
export const linesOf = (scheme?: NotificationScheme): Line[] =>
  (scheme?.notificationSchemeEvents ?? []).flatMap(({ event, notifications }) => (notifications ?? []).map((recipient) => ({ event: event?.id ?? 0, recipient })))

/** The lines as a request sends them. */
export const eventsOf = (lines: Line[]) => schemeEvents.flatMap(({ id }) => {
  const notifications = lines.filter((l) => l.event === id).map(({ recipient: { notificationType, parameter } }) => ({ notificationType: String(notificationType), ...(parameter && { parameter }) }))
  return notifications.length ? [{ event: { id: String(id) }, notifications }] : []
})

/** Names the recipients of a scheme that was read with all their details. */
export function useRecipients() {
  const { t } = useI18n()
  const roleName = useRoleName()
  return ({ notificationType, parameter = '', projectRole, user, field }: Recipient) => {
    switch (notificationType) {
      case 'ProjectRole': return t('access.role', { role: isolate(projectRole ? roleName(projectRole) : parameter) })
      case 'Group': return t('access.group', { group: isolate(parameter) })
      // The ID of someone that the reader can't see.
      case 'User': return isolate(user?.displayName || parameter)
      case 'UserCustomField': return field ? t('told.field', { field: isolate(field.name) }) : t('told.suspended', { field: isolate(parameter) })
    }
    const kind = recipientKinds[notificationType as RecipientKind]
    return kind ? t(kind) : notificationType ?? ''
  }
}
