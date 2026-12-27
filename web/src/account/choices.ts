import { useI18n } from 'vue-i18n'
import { useSessionStore } from '../stores/session'

export const kinds = ['assignment', 'mention', 'status', 'comment', 'update', 'message', 'rule'] as const
export type Kind = (typeof kinds)[number]
export type Choice = 'all' | 'app' | 'none'

/** What people can choose for each kind of event. */
export function useChoices() {
  const { t } = useI18n()
  const session = useSessionStore()
  const more = () => session.email || session.push
  /** Without email and devices, "all" and "app" mean the same. */
  const shown = <T extends string>(choice: T) => choice === 'app' && !more() ? 'all' : choice
  const everything = () => session.push ? (session.email ? 'notify.everywhere' : 'notify.devices') : session.email ? 'notify.all' : 'notify.inApp'
  const name = (choice: string) => t(shown(choice) === 'all' ? everything() : `notify.${choice}`)
  const options = () => (more() ? ['all', 'app', 'none'] : ['all', 'none']).map((value) => ({ value, label: name(value) }))
  return { shown, name, options }
}
