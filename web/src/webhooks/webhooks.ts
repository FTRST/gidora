import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'

export type Webhook = Schemas['SiteWebhook']
export type Delivery = Schemas['WebhookDelivery']
export type WebhookEvent = Schemas['WebhookEvent']

export const path = '/rest/gidora/1/webhook'
export const one = '/rest/gidora/1/webhook/{id}'

/** Every kind of event. A new one needs its name here and the message webhook.event.NAME. */
export const eventGroups: { title: string; events: WebhookEvent[] }[] = [
  { title: 'roles.issues', events: ['jira:issue_created', 'jira:issue_updated', 'jira:issue_deleted'] },
  { title: 'work.title', events: ['worklog_created', 'worklog_updated', 'worklog_deleted'] },
  { title: 'activity.comments', events: ['comment_created', 'comment_updated', 'comment_deleted'] },
  { title: 'attachment.title', events: ['attachment_created', 'attachment_deleted'] },
  { title: 'webhook.sprints', events: ['sprint_created', 'sprint_updated', 'sprint_started', 'sprint_closed', 'sprint_deleted'] },
  { title: 'nav.projects', events: ['project_created', 'project_updated', 'project_soft_deleted', 'project_restored_deleted', 'project_archived', 'project_restored_archived', 'project_deleted'] },
]
/** The key of a message that depends on a value. */
export const message = (...parts: string[]) => ['webhook', ...parts].join('.')
export const eventName = (event: WebhookEvent) => message('event', event.replace('jira:', ''))

/** 32 random bytes. The server never tells a secret, so it's made here. */
export const randomSecret = () => Array.from(crypto.getRandomValues(new Uint8Array(32)), (byte) => byte.toString(16).padStart(2, '0')).join('')
export const validSecret = (text: string) => [...text].length >= 16 && [...text].length <= 255 && !text.includes('\0')

export const change = (id: string, body: Schemas['WebhookChange']) => api.PUT(one, { params: { path: { id } }, body })

type Try = Pick<Schemas['WebhookTry'], 'status' | 'problem'>
export const arrived = ({ status = 0 }: Try) => status >= 200 && status < 300

/** What came of a try, and what to do about it. */
export function useTryText() {
  const { t } = useI18n()
  const advice = (status: number) => {
    if (status >= 300 && status < 400) return t('webhook.refused.redirect')
    if (status === 401 || status === 403) return t('webhook.refused.access')
    if (status === 404 || status === 410) return t('webhook.refused.missing')
    return t(status >= 500 ? 'webhook.refused.server' : 'webhook.refused.other')
  }
  return (x: Try) => {
    if (x.problem) return t(message('problem', x.problem))
    const answer = t('webhook.answered', { status: x.status ?? '' })
    return arrived(x) ? answer : `${answer} ${advice(x.status ?? 0)}`
  }
}
